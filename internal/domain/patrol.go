package domain

import "time"

// --- Patrol task ---

// PatrolTaskStatus enumerates patrol task lifecycle states.
type PatrolTaskStatus string

const (
	TaskDispatched PatrolTaskStatus = "dispatched"
	TaskAccepted   PatrolTaskStatus = "accepted"
	TaskInProgress PatrolTaskStatus = "in_progress"
	TaskCompleted  PatrolTaskStatus = "completed"
	TaskCancelled  PatrolTaskStatus = "cancelled"
)

// Active reports whether a task in this state still occupies its grid/slot and
// therefore blocks duplicate dispatch.
func (s PatrolTaskStatus) Active() bool {
	return s == TaskDispatched || s == TaskAccepted || s == TaskInProgress
}

// PatrolTask is a dispatchable patrol work order scoped to a grid and time slot.
type PatrolTask struct {
	ID             string              `json:"id"`
	GridID         GridID              `json:"grid_id"`
	Slot           TimeSlot            `json:"slot"`
	PrimaryOfficer string              `json:"primary_officer"`
	Collaborators  []CollaboratorTrace `json:"collaborators"`
	Status         PatrolTaskStatus    `json:"status"`
	Description    string              `json:"description"`
	CreatedAt      time.Time           `json:"created_at"`
	UpdatedAt      time.Time           `json:"updated_at"`
}

// IsActive reports whether the task blocks duplicate dispatch.
func (t *PatrolTask) IsActive() bool { return t.Status.Active() }

// IsParticipant reports whether officerID is the primary or a collaborator.
func (t *PatrolTask) IsParticipant(officerID string) bool {
	if t.PrimaryOfficer == officerID {
		return true
	}
	for _, c := range t.Collaborators {
		if c.OfficerID == officerID {
			return true
		}
	}
	return false
}

// Accept attempts to lock the task for officerID. If the task is already locked
// by another officer the caller is recorded as a collaborator and primary=false
// is returned without error (conflict resolution by timestamp ordering).
func (t *PatrolTask) Accept(officerID string, now time.Time) (primary bool, err error) {
	switch t.Status {
	case TaskDispatched:
		t.Status = TaskAccepted
		t.PrimaryOfficer = officerID
		t.UpdatedAt = now
		return true, nil
	case TaskAccepted, TaskInProgress:
		if t.PrimaryOfficer == officerID {
			return true, nil
		}
		t.Collaborators = append(t.Collaborators, CollaboratorTrace{
			OfficerID: officerID,
			At:        now,
			Reason:    "late_grab_collaborator",
		})
		t.UpdatedAt = now
		return false, nil
	default:
		return false, ErrInvalidTransition
	}
}

// Start moves an accepted task to in_progress.
func (t *PatrolTask) Start(now time.Time) error {
	if t.Status != TaskAccepted {
		return ErrInvalidTransition
	}
	t.Status = TaskInProgress
	t.UpdatedAt = now
	return nil
}

// Complete finalizes an in-progress or accepted task.
func (t *PatrolTask) Complete(now time.Time) error {
	if t.Status != TaskInProgress && t.Status != TaskAccepted {
		return ErrInvalidTransition
	}
	t.Status = TaskCompleted
	t.UpdatedAt = now
	return nil
}

// Cancel aborts a task that has not been completed.
func (t *PatrolTask) Cancel(now time.Time) error {
	if t.Status == TaskCompleted || t.Status == TaskCancelled {
		return ErrInvalidTransition
	}
	t.Status = TaskCancelled
	t.UpdatedAt = now
	return nil
}

// --- Patrol track ---

// TrackStatus enumerates patrol track lifecycle states.
type TrackStatus string

const (
	TrackActive      TrackStatus = "active"
	TrackInterrupted TrackStatus = "interrupted"
	TrackConfirmed   TrackStatus = "confirmed"
	TrackEnded       TrackStatus = "ended"
)

// TrackPoint is a single GPS breadcrumb on a patrol track.
type TrackPoint struct {
	At  time.Time `json:"at"`
	Loc GeoPoint  `json:"loc"`
}

// PatrolTrack accumulates breadcrumbs for a task and detects interruptions.
type PatrolTrack struct {
	TaskID   string       `json:"task_id"`
	Points   []TrackPoint `json:"points"`
	Status   TrackStatus  `json:"status"`
	LastSeen time.Time    `json:"last_seen"`
	Alarmed  bool         `json:"alarmed"`
}

// NewPatrolTrack builds an active track anchored at now.
func NewPatrolTrack(taskID string, now time.Time) *PatrolTrack {
	return &PatrolTrack{TaskID: taskID, Status: TrackActive, LastSeen: now}
}

// Append adds a breadcrumb and, if the track was interrupted, resumes it.
func (tr *PatrolTrack) Append(p TrackPoint) {
	tr.Points = append(tr.Points, p)
	tr.LastSeen = p.At
	if tr.Status == TrackInterrupted {
		tr.Status = TrackActive
		tr.Alarmed = false
	}
}

// MarkInterrupted flags the track as interrupted if the gap since LastSeen
// exceeds threshold. It returns true only when newly transitioning to
// interrupted (so callers notify exactly once).
func (tr *PatrolTrack) MarkInterrupted(now time.Time, threshold time.Duration) bool {
	if tr.Status == TrackEnded || tr.Status == TrackConfirmed {
		return false
	}
	if now.Sub(tr.LastSeen) <= threshold {
		return false
	}
	if tr.Status == TrackInterrupted {
		return false
	}
	tr.Status = TrackInterrupted
	tr.Alarmed = true
	return true
}

// ConfirmCallback acknowledges an interruption alarm, returning to confirmed.
func (tr *PatrolTrack) ConfirmCallback(now time.Time) error {
	if tr.Status != TrackInterrupted {
		return ErrInvalidTransition
	}
	tr.Status = TrackConfirmed
	tr.Alarmed = false
	tr.LastSeen = now
	return nil
}

// End terminates the track.
func (tr *PatrolTrack) End(now time.Time) error {
	if tr.Status == TrackEnded {
		return ErrInvalidTransition
	}
	tr.Status = TrackEnded
	tr.LastSeen = now
	return nil
}
