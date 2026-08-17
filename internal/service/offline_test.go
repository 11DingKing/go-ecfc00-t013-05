package service

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"qilianpatrol/internal/domain"
)

func TestOfflineSequentialReplay(t *testing.T) {
	c, clock := testContainer(t, testConfig())
	// pre-create a task and accept it so a track event can replay against it.
	base := clock.Now()
	task, err := c.Dispatch.Dispatch(DispatchTaskInput{GridID: "g1", Slot: domain.TimeSlot{Start: base, End: base.Add(time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Dispatch.Accept(task.ID, "o1"); err != nil {
		t.Fatal(err)
	}

	firePayload, _ := json.Marshal(map[string]any{"reporter_id": "o1", "task_id": task.ID, "lat": 38.0, "lon": 100.0})
	trackPayload, _ := json.Marshal(map[string]any{"task_id": task.ID, "officer_id": "o1", "lat": 38.001, "lon": 100.0})
	events := []OfflineEvent{
		{SeqID: 1, Type: "fire", Payload: firePayload},
		{SeqID: 2, Type: "track", Payload: trackPayload},
	}
	added := c.OfflineSvc.Enqueue(events)
	if len(added) != 2 {
		t.Fatalf("added=%d", len(added))
	}
	c.OfflineSvc.Process(context.Background())

	st := c.OfflineSvc.Status()
	if st.Sent != 2 || st.Failed != 0 || st.Pending != 0 {
		t.Fatalf("status=%+v", st)
	}
	// fire was created
	if len(c.Fire.List()) != 1 {
		t.Fatalf("fires=%d", len(c.Fire.List()))
	}
	// track breadcrumb appended
	tr, ok := c.Track.Get(task.ID)
	if !ok || len(tr.Points) != 1 {
		t.Fatalf("track points=%d", len(tr.Points))
	}
}

func TestOfflineRetryThenNotify(t *testing.T) {
	cfg := testConfig()
	cfg.OfflineRetryBackoff = time.Millisecond
	c, _ := testContainer(t, cfg)

	// invalid fire payload (empty reporter) always fails transmit.
	badPayload, _ := json.Marshal(map[string]any{"reporter_id": "", "lat": 38.0, "lon": 100.0})
	c.OfflineSvc.Enqueue([]OfflineEvent{{SeqID: 1, Type: "fire", Payload: badPayload}})
	c.OfflineSvc.Process(context.Background())

	st := c.OfflineSvc.Status()
	if st.Failed != 1 {
		t.Fatalf("expected 1 failed, got %+v", st)
	}
	evs := c.OfflineSvc.Events()
	if evs[0].Retries != cfg.OfflineMaxRetry {
		t.Fatalf("retries=%d want %d", evs[0].Retries, cfg.OfflineMaxRetry)
	}
	n := c.Notifier.(*domain.MemNotifier)
	found := false
	for _, a := range n.Alerts() {
		if a.Kind == domain.AlertOfflineFailure {
			found = true
		}
	}
	if !found {
		t.Fatal("expected offline failure alert")
	}
}

func TestOfflineIdempotentSeq(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	firePayload, _ := json.Marshal(map[string]any{"reporter_id": "o1", "lat": 38.0, "lon": 100.0})
	ev := OfflineEvent{SeqID: 7, Type: "fire", Payload: firePayload}

	a1 := c.OfflineSvc.Enqueue([]OfflineEvent{ev})
	if len(a1) != 1 {
		t.Fatalf("first enqueue=%d", len(a1))
	}
	// duplicate seq idempotently skipped
	a2 := c.OfflineSvc.Enqueue([]OfflineEvent{ev})
	if len(a2) != 0 {
		t.Fatalf("duplicate enqueue should be skipped, got %d", len(a2))
	}
	c.OfflineSvc.Process(context.Background())
	st := c.OfflineSvc.Status()
	if st.Sent != 1 {
		t.Fatalf("status=%+v", st)
	}
	// re-processing does not duplicate the fire
	c.OfflineSvc.Process(context.Background())
	if len(c.Fire.List()) != 1 {
		t.Fatalf("fires=%d after reprocess", len(c.Fire.List()))
	}
}

func TestOfflineUnknownTypeFails(t *testing.T) {
	c, _ := testContainer(t, testConfig())
	c.OfflineSvc.Enqueue([]OfflineEvent{{SeqID: 1, Type: "bogus", Payload: json.RawMessage(`{}`)}})
	c.OfflineSvc.Process(context.Background())
	st := c.OfflineSvc.Status()
	if st.Failed != 1 {
		t.Fatalf("expected failed, got %+v", st)
	}
}
