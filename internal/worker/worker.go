// Package worker runs background sweeps that enforce the platform's time-based
// business rules: fire triage escalation, patrol-track interruption alarms,
// infrared image verification deadlines, trespass assignment escalation, and
// offline outbox replay. Tick can be driven by Run on a real ticker or invoked
// directly with a controllable clock in tests.
package worker

import (
	"context"
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/service"
)

// Worker runs periodic rule sweeps over the service container.
type Worker struct {
	c   *service.Container
	cfg service.Config
}

// New builds a Worker for the given container.
func New(c *service.Container) *Worker {
	return &Worker{c: c, cfg: c.Config}
}

// Tick performs a single sweep of all rules once.
func (w *Worker) Tick(ctx context.Context) {
	w.checkFireEscalation(ctx)
	w.checkTrackAlarms(ctx)
	w.checkCameraDeadlines(ctx)
	w.checkTrespassEscalation(ctx)
	w.c.OfflineSvc.Process(ctx)
}

// Run drives Tick on a real ticker until ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(w.cfg.TickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Tick(ctx)
		}
	}
}

// checkFireEscalation escalates fires not triaged within the triage window.
func (w *Worker) checkFireEscalation(ctx context.Context) {
	now := w.c.Clock.Now()
	for _, f := range w.c.Fire.List() {
		if ctx.Err() != nil {
			return
		}
		if f.Status != domain.FireReported {
			continue
		}
		if now.Sub(f.ReportedAt) > w.cfg.FireTriageTimeout {
			_, _ = w.c.FireSvc.AutoEscalate(f.ID)
		}
	}
}

// checkTrackAlarms flags tracks whose last breadcrumb is older than the
// interruption threshold.
func (w *Worker) checkTrackAlarms(ctx context.Context) {
	now := w.c.Clock.Now()
	for _, tr := range w.c.Track.List() {
		if ctx.Err() != nil {
			return
		}
		var newlyAlarmed bool
		_ = w.c.Track.Mutate(tr.TaskID, func(t *domain.PatrolTrack) error {
			if t.MarkInterrupted(now, w.cfg.TrackInterruptThreshold) {
				newlyAlarmed = true
			}
			return nil
		})
		if newlyAlarmed {
			w.c.Notifier.Notify(domain.Alert{
				Kind:     domain.AlertTrackInterruption,
				EntityID: tr.TaskID,
				Message:  "patrol track interrupted beyond threshold; callback required",
				At:       now,
			})
		}
	}
}

// checkCameraDeadlines flags images not verified within the verification window.
func (w *Worker) checkCameraDeadlines(ctx context.Context) {
	now := w.c.Clock.Now()
	for _, img := range w.c.Camera.ListImages() {
		if ctx.Err() != nil {
			return
		}
		if img.Status != domain.ImageCaptured && img.Status != domain.ImageClaimed {
			continue
		}
		if now.Sub(img.CapturedAt) > w.cfg.CameraVerifyDeadline {
			w.c.CameraSvc.MarkOverdue(img.ID)
		}
	}
}

// checkTrespassEscalation escalates trespass events not assigned within the
// assignment window.
func (w *Worker) checkTrespassEscalation(ctx context.Context) {
	now := w.c.Clock.Now()
	for _, e := range w.c.Trespass.List() {
		if ctx.Err() != nil {
			return
		}
		if e.Status != domain.TrespassReported {
			continue
		}
		if now.Sub(e.ReportedAt) > w.cfg.TrespassAssignDeadline {
			_, _ = w.c.TrespassSvc.AutoEscalate(e.ID)
		}
	}
}
