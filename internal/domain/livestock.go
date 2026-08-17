package domain

import "time"

// TrespassStatus enumerates livestock trespass event lifecycle states.
type TrespassStatus string

const (
	TrespassReported    TrespassStatus = "reported"
	TrespassAssigned    TrespassStatus = "assigned"
	TrespassOnSite      TrespassStatus = "on_site"
	TrespassRemediation TrespassStatus = "remediation"
	TrespassClosed      TrespassStatus = "closed"
	TrespassEscalated   TrespassStatus = "escalated"
)

// RemediationOrder is an enforcement work order issued against a trespass event.
type RemediationOrder struct {
	OrderID   string    `json:"order_id"`
	EventID   string    `json:"event_id"`
	IssuedBy  string    `json:"issued_by"`
	IssuedAt  time.Time `json:"issued_at"`
	Deadline  time.Time `json:"deadline"`
	Content   string    `json:"content"`
	Fulfilled bool      `json:"fulfilled"`
}

// TrespassEvent is a livestock boundary violation report.
type TrespassEvent struct {
	ID          string            `json:"id"`
	ReporterID  string            `json:"reporter_id"`
	GridID      GridID            `json:"grid_id"`
	Loc         GeoPoint          `json:"loc"`
	Description string            `json:"description"`
	ReportedAt  time.Time         `json:"reported_at"`
	Status      TrespassStatus    `json:"status"`
	AssignedTo  string            `json:"assigned_to"`
	AssignedAt  time.Time         `json:"assigned_at"`
	ArrivedAt   time.Time         `json:"arrived_at"`
	Remediation *RemediationOrder `json:"remediation"`
}

// NewTrespassEvent builds an event in the reported state.
func NewTrespassEvent(id, reporterID string, grid GridID, loc GeoPoint, desc string, now time.Time) *TrespassEvent {
	return &TrespassEvent{
		ID:          id,
		ReporterID:  reporterID,
		GridID:      grid,
		Loc:         loc,
		Description: desc,
		ReportedAt:  now,
		Status:      TrespassReported,
	}
}

// Assign dispatches a patroller to the event. Assigning the same officer again
// is idempotent; assigning a different officer to an already-assigned event is
// rejected.
func (e *TrespassEvent) Assign(officerID string, now time.Time) error {
	switch e.Status {
	case TrespassReported:
		e.AssignedTo = officerID
		e.AssignedAt = now
		e.Status = TrespassAssigned
		return nil
	case TrespassAssigned, TrespassOnSite, TrespassRemediation:
		if e.AssignedTo == officerID {
			return nil
		}
		return ErrAlreadyAssigned
	default:
		return ErrInvalidTransition
	}
}

// Arrive marks the assigned patroller on scene.
func (e *TrespassEvent) Arrive(now time.Time) error {
	if e.Status != TrespassAssigned {
		return ErrInvalidTransition
	}
	e.Status = TrespassOnSite
	e.ArrivedAt = now
	return nil
}

// IssueRemediation attaches an enforcement order to the event.
func (e *TrespassEvent) IssueRemediation(order *RemediationOrder, now time.Time) error {
	if e.Status != TrespassOnSite && e.Status != TrespassAssigned {
		return ErrInvalidTransition
	}
	order.EventID = e.ID
	order.IssuedAt = now
	e.Remediation = order
	e.Status = TrespassRemediation
	return nil
}

// Fulfill closes the event after remediation completion.
func (e *TrespassEvent) Fulfill(now time.Time) error {
	if e.Status != TrespassRemediation || e.Remediation == nil {
		return ErrInvalidTransition
	}
	e.Remediation.Fulfilled = true
	e.Status = TrespassClosed
	return nil
}

// Escalate marks the event as escalated (auto on assignment timeout).
func (e *TrespassEvent) Escalate(now time.Time) error {
	if e.Status == TrespassClosed || e.Status == TrespassEscalated {
		return ErrInvalidTransition
	}
	e.Status = TrespassEscalated
	return nil
}
