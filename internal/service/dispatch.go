package service

import (
	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/store"
)

// DispatchService handles patrol task dispatch, grab/accept conflict resolution,
// and track reporting.
type DispatchService struct {
	c *Container
}

// NewDispatchService builds a DispatchService bound to c.
func NewDispatchService(c *Container) *DispatchService {
	return &DispatchService{c: c}
}

// DispatchTaskInput describes a new patrol task to dispatch.
type DispatchTaskInput struct {
	GridID      domain.GridID
	Slot        domain.TimeSlot
	Description string
}

// Dispatch creates a patrol task, rejecting duplicates in the same grid and
// overlapping time slot.
func (s *DispatchService) Dispatch(in DispatchTaskInput) (*domain.PatrolTask, error) {
	if in.GridID == "" {
		return nil, domain.ErrInvalidInput
	}
	if !in.Slot.Valid() {
		return nil, domain.ErrInvalidInput
	}
	now := s.c.Clock.Now()
	t := &domain.PatrolTask{
		ID:          s.c.IDs.NewID("task"),
		GridID:      in.GridID,
		Slot:        in.Slot,
		Status:      domain.TaskDispatched,
		Description: in.Description,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.c.Patrol.CreateIfNoConflict(t); err != nil {
		return nil, err
	}
	return t, nil
}

// AcceptResult is the outcome of a work-order grab.
type AcceptResult struct {
	Task    *domain.PatrolTask
	Primary bool
}

// Accept attempts to lock taskID for officerID. If another officer already
// locked it, the caller is recorded as a collaborator and Primary is false.
func (s *DispatchService) Accept(taskID, officerID string) (*AcceptResult, error) {
	if officerID == "" {
		return nil, domain.ErrInvalidInput
	}
	now := s.c.Clock.Now()
	var primary bool
	err := s.c.Patrol.Mutate(taskID, func(t *domain.PatrolTask) error {
		var e error
		primary, e = t.Accept(officerID, now)
		return e
	})
	if err != nil {
		return nil, err
	}
	t, _ := s.c.Patrol.Get(taskID)
	return &AcceptResult{Task: t, Primary: primary}, nil
}

// Start moves a task to in_progress; the officer must be a participant.
func (s *DispatchService) Start(taskID, officerID string) (*domain.PatrolTask, error) {
	now := s.c.Clock.Now()
	err := s.c.Patrol.Mutate(taskID, func(t *domain.PatrolTask) error {
		if !t.IsParticipant(officerID) {
			return domain.ErrConflict
		}
		return t.Start(now)
	})
	if err != nil {
		return nil, err
	}
	t, _ := s.c.Patrol.Get(taskID)
	return t, nil
}

// Complete finalizes a task; the officer must be a participant.
func (s *DispatchService) Complete(taskID, officerID string) (*domain.PatrolTask, error) {
	now := s.c.Clock.Now()
	err := s.c.Patrol.Mutate(taskID, func(t *domain.PatrolTask) error {
		if !t.IsParticipant(officerID) {
			return domain.ErrConflict
		}
		return t.Complete(now)
	})
	if err != nil {
		return nil, err
	}
	t, _ := s.c.Patrol.Get(taskID)
	return t, nil
}

// Cancel aborts a task.
func (s *DispatchService) Cancel(taskID string) (*domain.PatrolTask, error) {
	now := s.c.Clock.Now()
	err := s.c.Patrol.Mutate(taskID, func(t *domain.PatrolTask) error {
		return t.Cancel(now)
	})
	if err != nil {
		return nil, err
	}
	t, _ := s.c.Patrol.Get(taskID)
	return t, nil
}

// ReportTrack appends a breadcrumb for a task and updates the officer's
// last-known location. The officer must be a participant of the task.
func (s *DispatchService) ReportTrack(taskID, officerID string, loc domain.GeoPoint) (*domain.PatrolTrack, error) {
	t, ok := s.c.Patrol.Get(taskID)
	if !ok {
		return nil, domain.ErrNotFound
	}
	if !t.IsParticipant(officerID) {
		return nil, domain.ErrConflict
	}
	now := s.c.Clock.Now()
	if !s.c.Officer.UpdateLocation(officerID, loc, now) {
		s.c.Officer.Register(&store.Officer{ID: officerID, Loc: loc, LastSeen: now})
	}
	tr := s.c.Track.AppendOrCreate(taskID, domain.TrackPoint{At: now, Loc: loc})
	return tr, nil
}

// ConfirmTrackCallback acknowledges an interruption alarm for a track.
func (s *DispatchService) ConfirmTrackCallback(taskID string) (*domain.PatrolTrack, error) {
	now := s.c.Clock.Now()
	err := s.c.Track.Mutate(taskID, func(tr *domain.PatrolTrack) error {
		return tr.ConfirmCallback(now)
	})
	if err != nil {
		return nil, err
	}
	tr, _ := s.c.Track.Get(taskID)
	return tr, nil
}

// GetTask returns a task by id.
func (s *DispatchService) GetTask(taskID string) (*domain.PatrolTask, error) {
	t, ok := s.c.Patrol.Get(taskID)
	if !ok {
		return nil, domain.ErrNotFound
	}
	return t, nil
}

// RegisterOfficer registers a patroller.
func (s *DispatchService) RegisterOfficer(id, name string, loc domain.GeoPoint) {
	s.c.Officer.Register(&store.Officer{ID: id, Name: name, Loc: loc, LastSeen: s.c.Clock.Now()})
}
