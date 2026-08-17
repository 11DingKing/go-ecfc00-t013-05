package service

import (
	"time"

	"qilianpatrol/internal/domain"
)

// TrespassService handles livestock trespass events from report through
// remediation.
type TrespassService struct {
	c *Container
}

// NewTrespassService builds a TrespassService bound to c.
func NewTrespassService(c *Container) *TrespassService {
	return &TrespassService{c: c}
}

// ReportTrespassInput describes a new trespass event.
type ReportTrespassInput struct {
	ReporterID  string
	GridID      domain.GridID
	Loc         domain.GeoPoint
	Description string
}

// Report creates a trespass event.
func (s *TrespassService) Report(in ReportTrespassInput) (*domain.TrespassEvent, error) {
	if in.ReporterID == "" || in.GridID == "" {
		return nil, domain.ErrInvalidInput
	}
	now := s.c.Clock.Now()
	e := domain.NewTrespassEvent(s.c.IDs.NewID("tres"), in.ReporterID, in.GridID, in.Loc, in.Description, now)
	s.c.Trespass.Put(e)
	return e, nil
}

// Assign dispatches a specific patroller to the event.
func (s *TrespassService) Assign(eventID, officerID string) (*domain.TrespassEvent, error) {
	now := s.c.Clock.Now()
	err := s.c.Trespass.Mutate(eventID, func(e *domain.TrespassEvent) error {
		return e.Assign(officerID, now)
	})
	if err != nil {
		return nil, err
	}
	e, _ := s.c.Trespass.Get(eventID)
	return e, nil
}

// AssignNearest finds the closest registered patroller and assigns them. Returns
// the assigned officer id and the event.
func (s *TrespassService) AssignNearest(eventID string) (*domain.TrespassEvent, string, error) {
	e, ok := s.c.Trespass.Get(eventID)
	if !ok {
		return nil, "", domain.ErrNotFound
	}
	officer, err := s.c.Officer.FindNearest(e.Loc)
	if err != nil {
		return nil, "", err
	}
	updated, err := s.Assign(eventID, officer.ID)
	if err != nil {
		return nil, "", err
	}
	return updated, officer.ID, nil
}

// Arrive marks the assigned patroller on scene.
func (s *TrespassService) Arrive(eventID string) (*domain.TrespassEvent, error) {
	now := s.c.Clock.Now()
	err := s.c.Trespass.Mutate(eventID, func(e *domain.TrespassEvent) error {
		return e.Arrive(now)
	})
	if err != nil {
		return nil, err
	}
	e, _ := s.c.Trespass.Get(eventID)
	return e, nil
}

// IssueRemediation attaches an enforcement order issued by an enforcer.
func (s *TrespassService) IssueRemediation(eventID, enforcerID, content string, deadline time.Time) (*domain.TrespassEvent, error) {
	order := &domain.RemediationOrder{
		OrderID:  s.c.IDs.NewID("rem"),
		IssuedBy: enforcerID,
		Deadline: deadline,
		Content:  content,
	}
	err := s.c.Trespass.Mutate(eventID, func(e *domain.TrespassEvent) error {
		return e.IssueRemediation(order, s.c.Clock.Now())
	})
	if err != nil {
		return nil, err
	}
	e, _ := s.c.Trespass.Get(eventID)
	return e, nil
}

// Fulfill closes the event after remediation.
func (s *TrespassService) Fulfill(eventID string) (*domain.TrespassEvent, error) {
	err := s.c.Trespass.Mutate(eventID, func(e *domain.TrespassEvent) error {
		return e.Fulfill(s.c.Clock.Now())
	})
	if err != nil {
		return nil, err
	}
	e, _ := s.c.Trespass.Get(eventID)
	return e, nil
}

// AutoEscalate escalates an event that missed its assignment window and notifies.
func (s *TrespassService) AutoEscalate(eventID string) (*domain.TrespassEvent, error) {
	now := s.c.Clock.Now()
	var already bool
	err := s.c.Trespass.Mutate(eventID, func(e *domain.TrespassEvent) error {
		if e.Status == domain.TrespassEscalated || e.Status == domain.TrespassClosed {
			already = true
			return nil
		}
		return e.Escalate(now)
	})
	if err != nil {
		return nil, err
	}
	if !already {
		s.c.Notifier.Notify(domain.Alert{
			Kind:     domain.AlertTrespassEscalation,
			EntityID: eventID,
			Message:  "trespass assignment window exceeded; auto-escalated",
			At:       now,
		})
	}
	e, _ := s.c.Trespass.Get(eventID)
	return e, nil
}

// Get returns an event by id.
func (s *TrespassService) Get(eventID string) (*domain.TrespassEvent, error) {
	e, ok := s.c.Trespass.Get(eventID)
	if !ok {
		return nil, domain.ErrNotFound
	}
	return e, nil
}
