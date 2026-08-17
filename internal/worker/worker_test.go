package worker

import (
	"context"
	"testing"
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/service"
)

func testContainer(cfg service.Config) (*service.Container, *domain.FakeClock) {
	clock := domain.NewFakeClock(time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC))
	c := service.NewContainer(cfg, clock, domain.RandIDGenerator{}, domain.NewMemNotifier())
	return c, clock
}

func baseConfig() service.Config {
	return service.Config{
		FireTriageTimeout:       15 * time.Minute,
		TrackInterruptThreshold: 30 * time.Minute,
		CameraVerifyDeadline:    48 * time.Hour,
		TrespassAssignDeadline:  2 * time.Hour,
		FireDedupWindow:         5 * time.Minute,
		FireDedupRadius:         500,
		OfflineMaxRetry:         3,
		OfflineRetryBackoff:     time.Millisecond,
	}
}

func TestWorkerFireEscalationTimeout(t *testing.T) {
	c, clock := testContainer(baseConfig())
	w := New(c)
	loc := domain.GeoPoint{Lat: 38, Lon: 100}
	r, err := c.FireSvc.Report(service.ReportFireInput{ReporterID: "o1", Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	// within window -> not escalated
	clock.Advance(10 * time.Minute)
	w.Tick(context.Background())
	f, _ := c.Fire.Get(r.Fire.ID)
	if f.Status != domain.FireReported {
		t.Fatalf("should still be reported, got %s", f.Status)
	}
	// past window -> escalated
	clock.Advance(10 * time.Minute)
	w.Tick(context.Background())
	f, _ = c.Fire.Get(r.Fire.ID)
	if f.Status != domain.FireEscalated {
		t.Fatalf("should be escalated, got %s", f.Status)
	}
}

func TestWorkerTrackInterruptionAlarm(t *testing.T) {
	c, clock := testContainer(baseConfig())
	w := New(c)
	base := clock.Now()
	task, err := c.Dispatch.Dispatch(service.DispatchTaskInput{GridID: "g1", Slot: domain.TimeSlot{Start: base, End: base.Add(2 * time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Dispatch.Accept(task.ID, "o1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Dispatch.ReportTrack(task.ID, "o1", domain.GeoPoint{Lat: 38, Lon: 100}); err != nil {
		t.Fatal(err)
	}
	// within threshold -> no alarm
	clock.Advance(20 * time.Minute)
	w.Tick(context.Background())
	tr, _ := c.Track.Get(task.ID)
	if tr.Status != domain.TrackActive {
		t.Fatalf("should be active, got %s", tr.Status)
	}
	// past threshold -> interrupted + alarm
	clock.Advance(31 * time.Minute)
	w.Tick(context.Background())
	tr, _ = c.Track.Get(task.ID)
	if tr.Status != domain.TrackInterrupted {
		t.Fatalf("should be interrupted, got %s", tr.Status)
	}
	n := c.Notifier.(*domain.MemNotifier)
	found := false
	for _, a := range n.Alerts() {
		if a.Kind == domain.AlertTrackInterruption && a.EntityID == task.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("expected track interruption alert")
	}
	// second tick does not double-alarm
	before := len(n.Alerts())
	w.Tick(context.Background())
	after := len(n.Alerts())
	if after != before {
		t.Fatalf("double alarm: before=%d after=%d", before, after)
	}
}

func TestWorkerCameraOverdue(t *testing.T) {
	c, clock := testContainer(baseConfig())
	w := New(c)
	img, err := c.CameraSvc.UploadImage("cam1", clock.Now())
	if err != nil {
		t.Fatal(err)
	}
	// within deadline -> fine
	clock.Advance(40 * time.Hour)
	w.Tick(context.Background())
	got, _ := c.Camera.GetImage(img.ID)
	if got.Status != domain.ImageCaptured {
		t.Fatalf("should be captured, got %s", got.Status)
	}
	// past deadline -> overdue
	clock.Advance(10 * time.Hour)
	w.Tick(context.Background())
	got, _ = c.Camera.GetImage(img.ID)
	if got.Status != domain.ImageOverdue {
		t.Fatalf("should be overdue, got %s", got.Status)
	}
}

func TestWorkerTrespassEscalation(t *testing.T) {
	c, clock := testContainer(baseConfig())
	w := New(c)
	e, err := c.TrespassSvc.Report(service.ReportTrespassInput{ReporterID: "o1", GridID: "g1", Loc: domain.GeoPoint{Lat: 38, Lon: 100}})
	if err != nil {
		t.Fatal(err)
	}
	// within window -> not escalated
	clock.Advance(1 * time.Hour)
	w.Tick(context.Background())
	got, _ := c.Trespass.Get(e.ID)
	if got.Status != domain.TrespassReported {
		t.Fatalf("should be reported, got %s", got.Status)
	}
	// past window -> escalated
	clock.Advance(2 * time.Hour)
	w.Tick(context.Background())
	got, _ = c.Trespass.Get(e.ID)
	if got.Status != domain.TrespassEscalated {
		t.Fatalf("should be escalated, got %s", got.Status)
	}
	n := c.Notifier.(*domain.MemNotifier)
	found := false
	for _, a := range n.Alerts() {
		if a.Kind == domain.AlertTrespassEscalation {
			found = true
		}
	}
	if !found {
		t.Fatal("expected trespass escalation alert")
	}
}

func TestWorkerTrespassAssignPreventsEscalation(t *testing.T) {
	c, clock := testContainer(baseConfig())
	w := New(c)
	e, err := c.TrespassSvc.Report(service.ReportTrespassInput{ReporterID: "o1", GridID: "g1", Loc: domain.GeoPoint{Lat: 38, Lon: 100}})
	if err != nil {
		t.Fatal(err)
	}
	c.Dispatch.RegisterOfficer("o1", "Alice", domain.GeoPoint{Lat: 38, Lon: 100})
	if _, _, err := c.TrespassSvc.AssignNearest(e.ID); err != nil {
		t.Fatal(err)
	}
	clock.Advance(3 * time.Hour)
	w.Tick(context.Background())
	got, _ := c.Trespass.Get(e.ID)
	if got.Status != domain.TrespassAssigned {
		t.Fatalf("assigned event should not escalate, got %s", got.Status)
	}
}
