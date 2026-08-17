package service

import (
	"testing"
	"time"

	"qilianpatrol/internal/domain"
)

func TestFireServiceReportDedup(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	loc := domain.GeoPoint{Lat: 38.0, Lon: 100.0}

	r1, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o1", Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	if !r1.Created {
		t.Fatal("first report should create")
	}
	r2, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o2", Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	if r2.Created {
		t.Fatal("duplicate report should not create")
	}
	if r2.Fire.ID != r1.Fire.ID {
		t.Fatalf("dup should reference same fire: %s vs %s", r2.Fire.ID, r1.Fire.ID)
	}
	if len(r2.Fire.Collaborators) != 1 || r2.Fire.Collaborators[0].OfficerID != "o2" {
		t.Fatalf("collaborators=%+v", r2.Fire.Collaborators)
	}
	// invalid input
	if _, err := c.FireSvc.Report(ReportFireInput{ReporterID: "", Loc: loc}); err != domain.ErrInvalidInput {
		t.Fatalf("empty reporter: want ErrInvalidInput, got %v", err)
	}
}

func TestFireServiceTriage(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	loc := domain.GeoPoint{Lat: 38.0, Lon: 100.0}
	r, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o1", Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	f, err := c.FireSvc.Triage(r.Fire.ID, domain.FireLevelHigh, "disp1")
	if err != nil {
		t.Fatal(err)
	}
	if f.Status != domain.FireTriaged || f.Level != domain.FireLevelHigh {
		t.Fatalf("status=%s level=%s", f.Status, f.Level)
	}
	// re-triage errors
	if _, err := c.FireSvc.Triage(r.Fire.ID, domain.FireLevelLow, "disp1"); err != domain.ErrAlreadyTriaged {
		t.Fatalf("re-triage: want ErrAlreadyTriaged, got %v", err)
	}
	// unknown fire
	if _, err := c.FireSvc.Triage("nope", domain.FireLevelLow, "d"); err != domain.ErrNotFound {
		t.Fatalf("unknown: want ErrNotFound, got %v", err)
	}
}

func TestFireServiceAutoEscalateNotifiesOnce(t *testing.T) {
	c, clock := testContainer(t, testConfig())
	loc := domain.GeoPoint{Lat: 38.0, Lon: 100.0}
	r, err := c.FireSvc.Report(ReportFireInput{ReporterID: "o1", Loc: loc})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(16 * 15 * time.Minute)
	f, err := c.FireSvc.AutoEscalate(r.Fire.ID)
	if err != nil {
		t.Fatal(err)
	}
	if f.Status != domain.FireEscalated {
		t.Fatalf("status=%s", f.Status)
	}
	// second escalation is a no-op but must not double-notify
	_, _ = c.FireSvc.AutoEscalate(r.Fire.ID)
	n := c.Notifier.(*domain.MemNotifier)
	alerts := n.Alerts()
	count := 0
	for _, a := range alerts {
		if a.Kind == domain.AlertFireEscalation {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 escalation alert, got %d", count)
	}
}
