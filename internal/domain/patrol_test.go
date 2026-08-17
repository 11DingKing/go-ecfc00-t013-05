package domain

import (
	"testing"
	"time"
)

func TestPatrolTaskAcceptPrimaryLocks(t *testing.T) {
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	task := &PatrolTask{ID: "t1", Status: TaskDispatched}

	primary, err := task.Accept("officer-a", now)
	if err != nil {
		t.Fatalf("first accept: %v", err)
	}
	if !primary {
		t.Fatal("first accept should be primary")
	}
	if task.PrimaryOfficer != "officer-a" || task.Status != TaskAccepted {
		t.Fatalf("state=%s primary=%s", task.Status, task.PrimaryOfficer)
	}

	// idempotent re-accept by same officer stays primary
	primary, err = task.Accept("officer-a", now)
	if err != nil || !primary {
		t.Fatalf("re-accept same officer: primary=%v err=%v", primary, err)
	}
}

func TestPatrolTaskAcceptLateBecomesCollaborator(t *testing.T) {
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	task := &PatrolTask{ID: "t1", Status: TaskDispatched}

	if _, err := task.Accept("officer-a", now); err != nil {
		t.Fatal(err)
	}
	primary, err := task.Accept("officer-b", now.Add(time.Second))
	if err != nil {
		t.Fatalf("late accept: %v", err)
	}
	if primary {
		t.Fatal("late acceptor should not be primary")
	}
	if len(task.Collaborators) != 1 || task.Collaborators[0].OfficerID != "officer-b" {
		t.Fatalf("collaborators=%+v", task.Collaborators)
	}
	if task.PrimaryOfficer != "officer-a" {
		t.Fatalf("primary changed to %s", task.PrimaryOfficer)
	}
}

func TestPatrolTaskTransitions(t *testing.T) {
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	task := &PatrolTask{ID: "t1", Status: TaskDispatched}

	// cannot complete before accepting
	if err := task.Complete(now); err != ErrInvalidTransition {
		t.Fatalf("complete from dispatched: want ErrInvalidTransition, got %v", err)
	}
	if _, err := task.Accept("o", now); err != nil {
		t.Fatal(err)
	}
	if err := task.Start(now); err != nil {
		t.Fatal(err)
	}
	if task.Status != TaskInProgress {
		t.Fatalf("status=%s", task.Status)
	}
	if err := task.Complete(now); err != nil {
		t.Fatal(err)
	}
	// cannot cancel completed
	if err := task.Cancel(now); err != ErrInvalidTransition {
		t.Fatalf("cancel completed: want ErrInvalidTransition, got %v", err)
	}
}

func TestTimeSlotOverlaps(t *testing.T) {
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	a := TimeSlot{Start: base, End: base.Add(time.Hour)}
	b := TimeSlot{Start: base.Add(30 * time.Minute), End: base.Add(2 * time.Hour)}
	c := TimeSlot{Start: base.Add(time.Hour), End: base.Add(2 * time.Hour)} // touches end, half-open
	if !a.Overlaps(b) {
		t.Fatal("overlapping slots should overlap")
	}
	if a.Overlaps(c) {
		t.Fatal("half-open adjacent slots should not overlap")
	}
	if !(TimeSlot{Start: base, End: base}).Valid() {
		// zero-duration invalid
	}
	if (TimeSlot{Start: base, End: base}).Valid() {
		t.Fatal("zero-duration slot should be invalid")
	}
}

func TestPatrolTrackInterruption(t *testing.T) {
	start := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	tr := NewPatrolTrack("task1", start)
	tr.Append(TrackPoint{At: start, Loc: GeoPoint{Lat: 38, Lon: 100}})

	// within threshold -> not interrupted
	if tr.MarkInterrupted(start.Add(20*time.Minute), 30*time.Minute) {
		t.Fatal("should not interrupt within threshold")
	}
	// beyond threshold -> newly interrupted
	if !tr.MarkInterrupted(start.Add(31*time.Minute), 30*time.Minute) {
		t.Fatal("should interrupt beyond threshold")
	}
	if tr.Status != TrackInterrupted || !tr.Alarmed {
		t.Fatalf("status=%s alarmed=%v", tr.Status, tr.Alarmed)
	}
	// second call does not re-report
	if tr.MarkInterrupted(start.Add(40*time.Minute), 30*time.Minute) {
		t.Fatal("should not re-report interruption")
	}
	// confirm callback resumes
	if err := tr.ConfirmCallback(start.Add(41 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if tr.Status != TrackConfirmed {
		t.Fatalf("status=%s", tr.Status)
	}
	// new breadcrumb after interruption resumes active
	tr2 := NewPatrolTrack("task2", start)
	tr2.MarkInterrupted(start.Add(31*time.Minute), 30*time.Minute)
	tr2.Append(TrackPoint{At: start.Add(35 * time.Minute), Loc: GeoPoint{Lat: 38, Lon: 100}})
	if tr2.Status != TrackActive || tr2.Alarmed {
		t.Fatalf("resume failed: status=%s alarmed=%v", tr2.Status, tr2.Alarmed)
	}
}
