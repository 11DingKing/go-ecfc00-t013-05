package store

import (
	"sync"
	"testing"
	"time"

	"qilianpatrol/internal/domain"
)

func TestPatrolStoreDuplicateDispatchRejected(t *testing.T) {
	s := NewPatrolStore()
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	slot := domain.TimeSlot{Start: base, End: base.Add(time.Hour)}
	t1 := &domain.PatrolTask{ID: "t1", GridID: "g1", Slot: slot, Status: domain.TaskDispatched}
	if err := s.CreateIfNoConflict(t1); err != nil {
		t.Fatalf("first: %v", err)
	}
	// overlapping slot same grid -> rejected
	over := &domain.PatrolTask{ID: "t2", GridID: "g1", Slot: domain.TimeSlot{Start: base.Add(30 * time.Minute), End: base.Add(2 * time.Hour)}, Status: domain.TaskDispatched}
	if err := s.CreateIfNoConflict(over); err != domain.ErrDuplicateDispatch {
		t.Fatalf("overlap: want ErrDuplicateDispatch, got %v", err)
	}
	// different grid -> ok
	t3 := &domain.PatrolTask{ID: "t3", GridID: "g2", Slot: slot, Status: domain.TaskDispatched}
	if err := s.CreateIfNoConflict(t3); err != nil {
		t.Fatalf("other grid: %v", err)
	}
	// adjacent (non-overlapping) slot same grid -> ok
	adj := &domain.PatrolTask{ID: "t4", GridID: "g1", Slot: domain.TimeSlot{Start: base.Add(time.Hour), End: base.Add(2 * time.Hour)}, Status: domain.TaskDispatched}
	if err := s.CreateIfNoConflict(adj); err != nil {
		t.Fatalf("adjacent: %v", err)
	}
	// completed task does not block
	t1.Status = domain.TaskCompleted
	t5 := &domain.PatrolTask{ID: "t5", GridID: "g1", Slot: slot, Status: domain.TaskDispatched}
	if err := s.CreateIfNoConflict(t5); err != nil {
		t.Fatalf("after complete: %v", err)
	}
}

func TestFireStoreCreateOrCollaborate(t *testing.T) {
	s := NewFireStore()
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	loc := domain.GeoPoint{Lat: 38.0, Lon: 100.0}
	f1 := domain.NewFireReport("f1", "o1", "t1", loc, now)
	created, id := s.CreateOrCollaborate(f1, 5*time.Minute, 500)
	if !created || id != "f1" {
		t.Fatalf("first created=%v id=%s", created, id)
	}
	// duplicate report -> collaborator
	f2 := domain.NewFireReport("f2", "o2", "t1", loc, now.Add(time.Minute))
	created, id = s.CreateOrCollaborate(f2, 5*time.Minute, 500)
	if created || id != "f1" {
		t.Fatalf("dup created=%v id=%s", created, id)
	}
	got, _ := s.Get("f1")
	if len(got.Collaborators) != 1 || got.Collaborators[0].OfficerID != "o2" {
		t.Fatalf("collaborators=%+v", got.Collaborators)
	}
}

func TestConcurrentAcceptOnlyOnePrimary(t *testing.T) {
	s := NewPatrolStore()
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	slot := domain.TimeSlot{Start: now, End: now.Add(time.Hour)}
	task := &domain.PatrolTask{ID: "t1", GridID: "g1", Slot: slot, Status: domain.TaskDispatched}
	_ = s.CreateIfNoConflict(task)

	var wg sync.WaitGroup
	primaries := make([]bool, 10)
	officers := make([]string, 10)
	for i := 0; i < 10; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			officer := "officer-" + string(rune('a'+i))
			var primary bool
			err := s.Mutate("t1", func(tk *domain.PatrolTask) error {
				var e error
				primary, e = tk.Accept(officer, now)
				return e
			})
			if err != nil {
				t.Errorf("accept %s: %v", officer, err)
				return
			}
			primaries[i] = primary
			officers[i] = officer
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
		t.Fatalf("expected exactly 1 primary, got %d", count)
	}
	got, _ := s.Get("t1")
	if len(got.Collaborators) != 9 {
		t.Fatalf("expected 9 collaborators, got %d", len(got.Collaborators))
	}
}

func TestOfficerStoreFindNearest(t *testing.T) {
	s := NewOfficerStore()
	s.Register(&Officer{ID: "a", Loc: domain.GeoPoint{Lat: 38.0, Lon: 100.0}})
	s.Register(&Officer{ID: "b", Loc: domain.GeoPoint{Lat: 38.01, Lon: 100.0}})
	s.Register(&Officer{ID: "c", Loc: domain.GeoPoint{Lat: 39.0, Lon: 101.0}})

	target := domain.GeoPoint{Lat: 38.0005, Lon: 100.0}
	best, err := s.FindNearest(target)
	if err != nil {
		t.Fatal(err)
	}
	if best.ID != "a" {
		t.Fatalf("nearest=%s want a", best.ID)
	}
	// update location and recheck
	s.UpdateLocation("a", domain.GeoPoint{Lat: 39.5, Lon: 101.0}, time.Now())
	best, _ = s.FindNearest(target)
	if best.ID != "b" {
		t.Fatalf("after move nearest=%s want b", best.ID)
	}
	// empty store errors
	empty := NewOfficerStore()
	if _, err := empty.FindNearest(target); err != domain.ErrNoOfficer {
		t.Fatalf("empty: want ErrNoOfficer, got %v", err)
	}
}
