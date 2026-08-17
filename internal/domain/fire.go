package domain

import "time"

// FireLevel is the triage-assigned severity of a fire report.
type FireLevel string

const (
	FireLevelLow    FireLevel = "low"
	FireLevelMedium FireLevel = "medium"
	FireLevelHigh   FireLevel = "high"
)

// Valid reports whether l is a recognized fire level.
func (l FireLevel) Valid() bool {
	return l == FireLevelLow || l == FireLevelMedium || l == FireLevelHigh
}

// FireStatus enumerates fire report lifecycle states.
type FireStatus string

const (
	FireReported  FireStatus = "reported"
	FireTriaged   FireStatus = "triaged"
	FireEscalated FireStatus = "escalated"
	FireClosed    FireStatus = "closed"
)

// FireReport is a fire/hazard report filed by a patroller.
type FireReport struct {
	ID            string              `json:"id"`
	ReporterID    string              `json:"reporter_id"`
	TaskID        string              `json:"task_id"`
	Loc           GeoPoint            `json:"loc"`
	ReportedAt    time.Time           `json:"reported_at"`
	Status        FireStatus          `json:"status"`
	Level         FireLevel           `json:"level"`
	TriagedAt     time.Time           `json:"triaged_at"`
	TriagedBy     string              `json:"triaged_by"`
	EscalatedAt   time.Time           `json:"escalated_at"`
	Collaborators []CollaboratorTrace `json:"collaborators"`
}

// NewFireReport builds a report in the reported state.
func NewFireReport(id, reporterID, taskID string, loc GeoPoint, now time.Time) *FireReport {
	return &FireReport{
		ID:         id,
		ReporterID: reporterID,
		TaskID:     taskID,
		Loc:        loc,
		ReportedAt: now,
		Status:     FireReported,
	}
}

// Triage assigns an initial severity level. Must occur while reported.
func (f *FireReport) Triage(level FireLevel, triagedBy string, now time.Time) error {
	if f.Status != FireReported {
		return ErrAlreadyTriaged
	}
	if !level.Valid() {
		return ErrInvalidInput
	}
	f.Level = level
	f.TriagedBy = triagedBy
	f.TriagedAt = now
	f.Status = FireTriaged
	return nil
}

// Escalate marks the fire as escalated (auto on triage timeout or manual).
func (f *FireReport) Escalate(now time.Time) error {
	if f.Status == FireClosed || f.Status == FireEscalated {
		return ErrInvalidTransition
	}
	f.Status = FireEscalated
	f.EscalatedAt = now
	return nil
}

// Close finalizes a fire.
func (f *FireReport) Close(now time.Time) error {
	if f.Status == FireClosed {
		return ErrInvalidTransition
	}
	f.Status = FireClosed
	return nil
}

// AddCollaborator records a late or duplicate reporter as a collaborator.
func (f *FireReport) AddCollaborator(officerID string, at time.Time) {
	f.Collaborators = append(f.Collaborators, CollaboratorTrace{
		OfficerID: officerID,
		At:        at,
		Reason:    "duplicate_report_collaborator",
	})
}

// IsDuplicateOf reports whether an existing open fire and a new report at loc/at
// should be deduplicated, given a time window and geographic radius.
func (f *FireReport) IsDuplicateOf(loc GeoPoint, at time.Time, window time.Duration, radius float64) bool {
	if f.Status == FireClosed {
		return false
	}
	if AbsDuration(at.Sub(f.ReportedAt)) > window {
		return false
	}
	if f.Loc.DistanceMeters(loc) > radius {
		return false
	}
	return true
}
