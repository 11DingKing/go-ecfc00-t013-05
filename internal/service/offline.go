package service

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/store"
)

// OfflineStatus enumerates outbox event lifecycle states.
type OfflineStatus string

const (
	OfflinePending OfflineStatus = "pending"
	OfflineSent    OfflineStatus = "sent"
	OfflineFailed  OfflineStatus = "failed"
)

// OfflineEvent is a locally-buffered report queued for sequential replay once
// connectivity returns.
type OfflineEvent struct {
	SeqID       int             `json:"seq_id"`
	Type        string          `json:"type"`
	Payload     json.RawMessage `json:"payload"`
	Status      OfflineStatus   `json:"status"`
	Retries     int             `json:"retries"`
	LastError   string          `json:"last_error"`
	CreatedAt   time.Time       `json:"created_at"`
	ProcessedAt time.Time       `json:"processed_at"`
}

// OfflineStatusReport summarizes the outbox.
type OfflineStatusReport struct {
	Total   int `json:"total"`
	Pending int `json:"pending"`
	Sent    int `json:"sent"`
	Failed  int `json:"failed"`
}

// OfflineService buffers events that could not be delivered while a terminal was
// offline and replays them in sequence on recovery, retrying failed events up to
// a configured limit before alerting the dispatcher for manual takeover.
type OfflineService struct {
	c      *Container
	mu     sync.Mutex
	events []*OfflineEvent
	known  map[int]bool
}

// NewOfflineService builds an OfflineService bound to c.
func NewOfflineService(c *Container) *OfflineService {
	return &OfflineService{c: c, known: make(map[int]bool)}
}

// Enqueue stores events that arrived in a single offline batch, preserving their
// client-assigned sequence order. Already-known sequence ids are skipped, making
// duplicate retransmission idempotent. It returns the events actually added.
func (s *OfflineService) Enqueue(events []OfflineEvent) []OfflineEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	added := make([]OfflineEvent, 0, len(events))
	now := s.c.Clock.Now()
	for _, e := range events {
		if s.known[e.SeqID] {
			continue
		}
		e.Status = OfflinePending
		e.CreatedAt = now
		s.known[e.SeqID] = true
		cp := e
		s.events = append(s.events, &cp)
		added = append(added, cp)
	}
	return added
}

// Process drains all pending events in sequence order. Each event is transmitted
// immediately; on failure it is retried up to OfflineMaxRetry times with
// OfflineRetryBackoff. After exhausting retries the event is marked failed and
// the dispatcher is notified for manual takeover.
func (s *OfflineService) Process(ctx context.Context) {
	s.mu.Lock()
	pending := make([]*OfflineEvent, 0, len(s.events))
	for _, e := range s.events {
		if e.Status == OfflinePending {
			pending = append(pending, e)
		}
	}
	s.mu.Unlock()

	for _, e := range pending {
		s.processOne(ctx, e)
	}
}

func (s *OfflineService) processOne(ctx context.Context, e *OfflineEvent) {
	maxAttempts := s.c.Config.OfflineMaxRetry + 1
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return
		}
		err := s.transmit(e)
		s.mu.Lock()
		if err == nil {
			e.Status = OfflineSent
			e.Retries = attempt - 1
			e.ProcessedAt = s.c.Clock.Now()
			s.mu.Unlock()
			return
		}
		e.LastError = err.Error()
		e.Retries = attempt - 1
		s.mu.Unlock()
		if attempt < maxAttempts {
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.c.Config.OfflineRetryBackoff):
			}
		}
	}
	// exhausted retries
	s.mu.Lock()
	e.Status = OfflineFailed
	e.ProcessedAt = s.c.Clock.Now()
	s.mu.Unlock()
	s.c.Notifier.Notify(domain.Alert{
		Kind:     domain.AlertOfflineFailure,
		EntityID: fmt.Sprintf("seq=%d", e.SeqID),
		Message:  fmt.Sprintf("offline replay failed after %d retries: %s; dispatcher takeover required", s.c.Config.OfflineMaxRetry, e.LastError),
		At:       s.c.Clock.Now(),
	})
}

// transmit applies a single buffered event to the appropriate service.
func (s *OfflineService) transmit(e *OfflineEvent) error {
	switch e.Type {
	case "fire":
		var p struct {
			ReporterID string  `json:"reporter_id"`
			TaskID     string  `json:"task_id"`
			Lat        float64 `json:"lat"`
			Lon        float64 `json:"lon"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("decode fire payload: %w", err)
		}
		_, err := s.c.FireSvc.Report(ReportFireInput{
			ReporterID: p.ReporterID,
			TaskID:     p.TaskID,
			Loc:        domain.GeoPoint{Lat: p.Lat, Lon: p.Lon},
		})
		return err
	case "track":
		var p struct {
			TaskID    string  `json:"task_id"`
			OfficerID string  `json:"officer_id"`
			Lat       float64 `json:"lat"`
			Lon       float64 `json:"lon"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("decode track payload: %w", err)
		}
		_, err := s.c.Dispatch.ReportTrack(p.TaskID, p.OfficerID, domain.GeoPoint{Lat: p.Lat, Lon: p.Lon})
		return err
	case "trespass":
		var p struct {
			ReporterID  string  `json:"reporter_id"`
			GridID      string  `json:"grid_id"`
			Lat         float64 `json:"lat"`
			Lon         float64 `json:"lon"`
			Description string  `json:"description"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("decode trespass payload: %w", err)
		}
		_, err := s.c.TrespassSvc.Report(ReportTrespassInput{
			ReporterID:  p.ReporterID,
			GridID:      domain.GridID(p.GridID),
			Loc:         domain.GeoPoint{Lat: p.Lat, Lon: p.Lon},
			Description: p.Description,
		})
		return err
	case "voice":
		var p struct {
			HerderID string `json:"herder_id"`
			Content  string `json:"content"`
			AudioRef string `json:"audio_ref"`
		}
		if err := json.Unmarshal(e.Payload, &p); err != nil {
			return fmt.Errorf("decode voice payload: %w", err)
		}
		s.c.Voice.Put(&store.VoiceMessage{
			ID:        s.c.IDs.NewID("voice"),
			HerderID:  p.HerderID,
			Content:   p.Content,
			AudioRef:  p.AudioRef,
			CreatedAt: s.c.Clock.Now(),
		})
		return nil
	default:
		return fmt.Errorf("unknown event type %q", e.Type)
	}
}

// Status reports outbox counts.
func (s *OfflineService) Status() OfflineStatusReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := OfflineStatusReport{Total: len(s.events)}
	for _, e := range s.events {
		switch e.Status {
		case OfflinePending:
			r.Pending++
		case OfflineSent:
			r.Sent++
		case OfflineFailed:
			r.Failed++
		}
	}
	return r
}

// Events returns a snapshot of all outbox events.
func (s *OfflineService) Events() []OfflineEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]OfflineEvent, len(s.events))
	for i, e := range s.events {
		out[i] = *e
	}
	return out
}
