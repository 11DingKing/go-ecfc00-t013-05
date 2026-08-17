package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/service"
)

func newTestServer(t *testing.T) (*service.Container, *domain.FakeClock, http.Handler) {
	t.Helper()
	clock := domain.NewFakeClock(time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC))
	cfg := service.Config{
		FireTriageTimeout:       15 * time.Minute,
		TrackInterruptThreshold: 30 * time.Minute,
		CameraVerifyDeadline:    48 * time.Hour,
		TrespassAssignDeadline:  2 * time.Hour,
		FireDedupWindow:         5 * time.Minute,
		FireDedupRadius:         500,
		OfflineMaxRetry:         3,
		OfflineRetryBackoff:     time.Millisecond,
	}
	c := service.NewContainer(cfg, clock, domain.RandIDGenerator{}, domain.NewMemNotifier())
	return c, clock, NewRouter(c)
}

func doRequest(t *testing.T, h http.Handler, method, target, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, target, &buf)
	req.Header.Set("Content-Type", "application/json")
	if role != "" {
		req.Header.Set("X-Role", role)
	}
	req = req.WithContext(context.Background())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder, v any) {
	t.Helper()
	if rec.Code >= 400 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), v); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
}

func TestAPIDispatchAndAccept(t *testing.T) {
	_, _, h := newTestServer(t)
	base := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	rec := doRequest(t, h, "POST", "/api/patrol-tasks", "dispatcher", map[string]any{
		"grid_id": "g1", "start": base.Format(time.RFC3339), "end": base.Add(time.Hour).Format(time.RFC3339),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("dispatch status=%d body=%s", rec.Code, rec.Body.String())
	}
	var task domain.PatrolTask
	decode(t, rec, &task)
	if task.Status != domain.TaskDispatched {
		t.Fatalf("status=%s", task.Status)
	}

	// wrong role rejected
	rec = doRequest(t, h, "POST", "/api/patrol-tasks/"+task.ID+"/accept", "herder", map[string]any{"officer_id": "o1"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("wrong role status=%d", rec.Code)
	}

	// accept as patroller
	rec = doRequest(t, h, "POST", "/api/patrol-tasks/"+task.ID+"/accept", "patroller", map[string]any{"officer_id": "o1"})
	var res struct {
		Task    *domain.PatrolTask `json:"task"`
		Primary bool               `json:"primary"`
	}
	decode(t, rec, &res)
	if !res.Primary || res.Task.PrimaryOfficer != "o1" {
		t.Fatalf("not primary: %+v", res)
	}
}

func TestAPIReportFireAndTriage(t *testing.T) {
	_, _, h := newTestServer(t)
	rec := doRequest(t, h, "POST", "/api/fires", "patroller", map[string]any{
		"reporter_id": "o1", "lat": 38.0, "lon": 100.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("report status=%d body=%s", rec.Code, rec.Body.String())
	}
	var res struct {
		Fire    *domain.FireReport `json:"fire"`
		Created bool               `json:"created"`
	}
	decode(t, rec, &res)
	if !res.Created {
		t.Fatal("should create")
	}

	// duplicate report -> collaborator
	rec = doRequest(t, h, "POST", "/api/fires", "patroller", map[string]any{
		"reporter_id": "o2", "lat": 38.0, "lon": 100.0,
	})
	decode(t, rec, &res)
	if res.Created || len(res.Fire.Collaborators) != 1 {
		t.Fatalf("dup created=%v collaborators=%d", res.Created, len(res.Fire.Collaborators))
	}

	// triage
	rec = doRequest(t, h, "POST", "/api/fires/"+res.Fire.ID+"/triage", "dispatcher", map[string]any{
		"level": "high", "triaged_by": "disp1",
	})
	var f domain.FireReport
	decode(t, rec, &f)
	if f.Status != domain.FireTriaged || f.Level != domain.FireLevelHigh {
		t.Fatalf("status=%s level=%s", f.Status, f.Level)
	}
}

func TestAPIOfflineSubmit(t *testing.T) {
	_, _, h := newTestServer(t)
	rec := doRequest(t, h, "POST", "/api/offline/submit", "patroller", []map[string]any{
		{"seq_id": 1, "type": "fire", "payload": map[string]any{"reporter_id": "o1", "lat": 38.0, "lon": 100.0}},
		{"seq_id": 2, "type": "voice", "payload": map[string]any{"herder_id": "h1", "content": "cattle near fence", "audio_ref": "v1.amr"}},
	})
	if rec.Code != http.StatusAccepted {
		t.Fatalf("submit status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Accepted int `json:"accepted"`
		Status   struct {
			Sent int `json:"sent"`
		} `json:"status"`
	}
	decode(t, rec, &resp)
	if resp.Accepted != 2 || resp.Status.Sent != 2 {
		t.Fatalf("accepted=%d sent=%d", resp.Accepted, resp.Status.Sent)
	}
	// status endpoint
	rec = doRequest(t, h, "GET", "/api/offline/status", "patroller", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status code=%d", rec.Code)
	}
}

func TestAPIRoleEnforcement(t *testing.T) {
	_, _, h := newTestServer(t)
	// patroller cannot dispatch
	rec := doRequest(t, h, "POST", "/api/patrol-tasks", "patroller", map[string]any{
		"grid_id": "g1", "start": "2026-08-16T10:00:00Z", "end": "2026-08-16T11:00:00Z",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("patroller dispatch status=%d", rec.Code)
	}
	// invalid role header
	rec = doRequest(t, h, "GET", "/healthz", "superuser", nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid role status=%d", rec.Code)
	}
}

func TestAPITrespassFlow(t *testing.T) {
	c, _, h := newTestServer(t)
	// register an officer first
	rec := doRequest(t, h, "POST", "/api/officers", "dispatcher", map[string]any{
		"id": "o1", "name": "Alice", "lat": 38.0, "lon": 100.0,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register officer status=%d body=%s", rec.Code, rec.Body.String())
	}
	// report trespass
	rec = doRequest(t, h, "POST", "/api/trespass", "herder", map[string]any{
		"reporter_id": "h1", "grid_id": "g1", "lat": 38.0001, "lon": 100.0, "description": "sheep inside reserve",
	})
	var e domain.TrespassEvent
	decode(t, rec, &e)
	if e.Status != domain.TrespassReported {
		t.Fatalf("status=%s", e.Status)
	}
	// assign nearest
	rec = doRequest(t, h, "POST", "/api/trespass/"+e.ID+"/assign-nearest", "dispatcher", nil)
	var assignResp struct {
		Event           *domain.TrespassEvent `json:"event"`
		AssignedOfficer string                `json:"assigned_officer"`
	}
	decode(t, rec, &assignResp)
	if assignResp.AssignedOfficer != "o1" || assignResp.Event.Status != domain.TrespassAssigned {
		t.Fatalf("assign officer=%s status=%s", assignResp.AssignedOfficer, assignResp.Event.Status)
	}
	// arrive
	rec = doRequest(t, h, "POST", "/api/trespass/"+e.ID+"/arrive", "patroller", nil)
	decode(t, rec, &e)
	if e.Status != domain.TrespassOnSite {
		t.Fatalf("status=%s", e.Status)
	}
	// issue remediation by enforcer
	rec = doRequest(t, h, "POST", "/api/trespass/"+e.ID+"/remediation", "enforcer", map[string]any{
		"enforcer_id": "law1", "content": "relocate livestock within 24h", "deadline": "2026-08-17T10:00:00Z",
	})
	decode(t, rec, &e)
	if e.Status != domain.TrespassRemediation || e.Remediation == nil {
		t.Fatalf("status=%s remediation=%+v", e.Status, e.Remediation)
	}
	// fulfill
	rec = doRequest(t, h, "POST", "/api/trespass/"+e.ID+"/fulfill", "enforcer", nil)
	decode(t, rec, &e)
	if e.Status != domain.TrespassClosed {
		t.Fatalf("status=%s", e.Status)
	}
	// sanity: container has the event
	if len(c.Trespass.List()) != 1 {
		t.Fatalf("events=%d", len(c.Trespass.List()))
	}
}
