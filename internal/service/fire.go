package service

import (
	"qilianpatrol/internal/domain"
)

// FireService handles fire reporting with deduplication and triage.
type FireService struct {
	c *Container
}

// NewFireService builds a FireService bound to c.
func NewFireService(c *Container) *FireService {
	return &FireService{c: c}
}

// ReportFireInput describes a new fire report.
type ReportFireInput struct {
	ReporterID string
	TaskID     string
	Loc        domain.GeoPoint
}

// ReportResult is the outcome of a fire report.
type ReportResult struct {
	Fire    *domain.FireReport
	Created bool
}

// Report creates a fire report, deduplicating against open fires within the
// configured time window and geographic radius. On a duplicate, the reporter is
// recorded as a collaborator on the existing fire and Created is false.
func (s *FireService) Report(in ReportFireInput) (*ReportResult, error) {
	if in.ReporterID == "" {
		return nil, domain.ErrInvalidInput
	}
	now := s.c.Clock.Now()
	f := domain.NewFireReport(s.c.IDs.NewID("fire"), in.ReporterID, in.TaskID, in.Loc, now)
	created, id := s.c.Fire.CreateOrCollaborate(f, s.c.Config.FireDedupWindow, s.c.Config.FireDedupRadius)
	existing, _ := s.c.Fire.Get(id)
	return &ReportResult{Fire: existing, Created: created}, nil
}

// Triage assigns a severity level to a reported fire.
func (s *FireService) Triage(fireID string, level domain.FireLevel, triagedBy string) (*domain.FireReport, error) {
	now := s.c.Clock.Now()
	err := s.c.Fire.Mutate(fireID, func(f *domain.FireReport) error {
		return f.Triage(level, triagedBy, now)
	})
	if err != nil {
		return nil, err
	}
	f, _ := s.c.Fire.Get(fireID)
	return f, nil
}

// AutoEscalate escalates a fire that missed its triage window and notifies.
func (s *FireService) AutoEscalate(fireID string) (*domain.FireReport, error) {
	now := s.c.Clock.Now()
	var alreadyEscalated bool
	err := s.c.Fire.Mutate(fireID, func(f *domain.FireReport) error {
		if f.Status == domain.FireEscalated || f.Status == domain.FireClosed {
			alreadyEscalated = true
			return nil
		}
		return f.Escalate(now)
	})
	if err != nil {
		return nil, err
	}
	if !alreadyEscalated {
		s.c.Notifier.Notify(domain.Alert{
			Kind:     domain.AlertFireEscalation,
			EntityID: fireID,
			Message:  "fire triage window exceeded; auto-escalated to forestry bureau",
			At:       now,
		})
	}
	f, _ := s.c.Fire.Get(fireID)
	return f, nil
}

// Close finalizes a fire.
func (s *FireService) Close(fireID string) (*domain.FireReport, error) {
	now := s.c.Clock.Now()
	err := s.c.Fire.Mutate(fireID, func(f *domain.FireReport) error {
		return f.Close(now)
	})
	if err != nil {
		return nil, err
	}
	f, _ := s.c.Fire.Get(fireID)
	return f, nil
}

// GetFire returns a fire by id.
func (s *FireService) GetFire(fireID string) (*domain.FireReport, error) {
	f, ok := s.c.Fire.Get(fireID)
	if !ok {
		return nil, domain.ErrNotFound
	}
	return f, nil
}
