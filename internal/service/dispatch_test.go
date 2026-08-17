package service

import (
	"sync"
	"testing"
	"time"

	"qilianpatrol/internal/domain"
)

func testContainer(t *testing.T, cfg Config) (*Container, *domain.FakeClock) {
	t.Helper()
	clock := domain.NewFakeClock(time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC))
	if cfg.FireDedupWindow == 0 {
		cfg = testConfig()
	}
	c := NewContainer(cfg, clock, domain.RandIDGenerator{}, domain.NewMemNotifier())
	return c, clock
}

func testConfig() Config {
	return Config{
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

func TestDispatchDuplicateGridSlot(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	slot := domain.TimeSlot{Start: base, End: base.Add(time.Hour)}
	if _, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g1", Slot: slot}); err != nil {
		t.Fatal(err)
	}
	// overlapping same grid -> duplicate
	_, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g1", Slot: domain.TimeSlot{Start: base.Add(30 * time.Minute), End: base.Add(2 * time.Hour)}})
	if err != domain.ErrDuplicateDispatch {
		t.Fatalf("want ErrDuplicateDispatch, got %v", err)
	}
	// invalid input
	if _, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "", Slot: slot}); err != domain.ErrInvalidInput {
		t.Fatalf("empty grid: want ErrInvalidInput, got %v", err)
	}
	if _, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g9", Slot: domain.TimeSlot{Start: base, End: base}}); err != domain.ErrInvalidInput {
		t.Fatalf("invalid slot: want ErrInvalidInput, got %v", err)
	}
}

func TestAcceptConflictFirstLocks(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	slot := domain.TimeSlot{Start: base, End: base.Add(time.Hour)}
	task, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g1", Slot: slot})
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	primaries := make([]bool, 2)
	mu := sync.Mutex{}
	ids := make([]bool, 2)
	for i := 0; i < 2; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := c.Dispatch.Accept(task.ID, "officer-"+string(rune('a'+i)))
			if err != nil {
				t.Errorf("accept: %v", err)
				return
			}
			mu.Lock()
			primaries[i] = res.Primary
			ids[i] = true
			mu.Unlock()
		}()
	}
	wg.Wait()

	count := 0
	for _, p := range primaries {
		if p {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected 1 primary, got %d", count)
	}
	got, _ := c.Patrol.Get(task.ID)
	if len(got.Collaborators) != 1 {
		t.Fatalf("expected 1 collaborator, got %d", len(got.Collaborators))
	}
}

func TestReportTrackAppends(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	task, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g1", Slot: domain.TimeSlot{Start: base, End: base.Add(time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Dispatch.Accept(task.ID, "o1"); err != nil {
		t.Fatal(err)
	}
	tr, err := c.Dispatch.ReportTrack(task.ID, "o1", domain.GeoPoint{Lat: 38, Lon: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.Points) != 1 {
		t.Fatalf("points=%d", len(tr.Points))
	}
	// non-participant cannot report track
	if _, err := c.Dispatch.ReportTrack(task.ID, "stranger", domain.GeoPoint{Lat: 38, Lon: 100}); err != domain.ErrConflict {
		t.Fatalf("stranger: want ErrConflict, got %v", err)
	}
	// unknown task
	if _, err := c.Dispatch.ReportTrack("nope", "o1", domain.GeoPoint{}); err != domain.ErrNotFound {
		t.Fatalf("unknown task: want ErrNotFound, got %v", err)
	}
	// officer location updated
	o, ok := c.Officer.Get("o1")
	if !ok || o.Loc.Lat != 38 {
		t.Fatalf("officer loc not updated: %+v", o)
	}
}
