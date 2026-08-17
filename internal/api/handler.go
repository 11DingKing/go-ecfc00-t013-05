package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/service"
	"qilianpatrol/internal/store"
)

// Handler holds all HTTP request handlers for the platform.
type Handler struct {
	c *service.Container
}

// NewHandler builds a Handler bound to the service container.
func NewHandler(c *service.Container) *Handler {
	return &Handler{c: c}
}

// --- helpers ---

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("empty request body")
		}
		return err
	}
	return nil
}

func errorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest, err.Error()
	case errors.Is(err, domain.ErrDuplicateDispatch):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrTaskLocked):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrAlreadyTriaged):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrAlreadyClaimed):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrAlreadyAssigned):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict, err.Error()
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, domain.ErrNoOfficer):
		return http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, domain.ErrInvalidTransition):
		return http.StatusConflict, err.Error()
	default:
		return http.StatusInternalServerError, err.Error()
	}
}

func writeErr(w http.ResponseWriter, err error) {
	code, msg := errorStatus(err)
	writeError(w, code, msg)
}

// --- health ---

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// --- patrol tasks ---

type dispatchTaskReq struct {
	GridID      string    `json:"grid_id"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Description string    `json:"description"`
}

func (h *Handler) DispatchTask(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	var req dispatchTaskReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := h.c.Dispatch.Dispatch(service.DispatchTaskInput{
		GridID:      domain.GridID(req.GridID),
		Slot:        domain.TimeSlot{Start: req.Start, End: req.End},
		Description: req.Description,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

type acceptReq struct {
	OfficerID string `json:"officer_id"`
}

func (h *Handler) AcceptTask(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var req acceptReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := h.c.Dispatch.Accept(r.PathValue("id"), req.OfficerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) StartTask(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var req acceptReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := h.c.Dispatch.Start(r.PathValue("id"), req.OfficerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) CompleteTask(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var req acceptReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	t, err := h.c.Dispatch.Complete(r.PathValue("id"), req.OfficerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

type trackReq struct {
	OfficerID string  `json:"officer_id"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
}

func (h *Handler) ReportTrack(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var req trackReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	tr, err := h.c.Dispatch.ReportTrack(r.PathValue("id"), req.OfficerID, domain.GeoPoint{Lat: req.Lat, Lon: req.Lon})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

func (h *Handler) ConfirmTrackCallback(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher, domain.RolePatroller) {
		return
	}
	tr, err := h.c.Dispatch.ConfirmTrackCallback(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tr)
}

// --- fire ---

type reportFireReq struct {
	ReporterID string  `json:"reporter_id"`
	TaskID     string  `json:"task_id"`
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
}

func (h *Handler) ReportFire(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var req reportFireReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	res, err := h.c.FireSvc.Report(service.ReportFireInput{
		ReporterID: req.ReporterID,
		TaskID:     req.TaskID,
		Loc:        domain.GeoPoint{Lat: req.Lat, Lon: req.Lon},
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

type triageReq struct {
	Level     string `json:"level"`
	TriagedBy string `json:"triaged_by"`
}

func (h *Handler) TriageFire(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	var req triageReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	f, err := h.c.FireSvc.Triage(r.PathValue("id"), domain.FireLevel(req.Level), req.TriagedBy)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) GetFire(w http.ResponseWriter, r *http.Request) {
	f, err := h.c.FireSvc.GetFire(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, f)
}

func (h *Handler) ListFires(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.c.Fire.List())
}

// --- cameras ---

type registerCameraReq struct {
	ID     string  `json:"id"`
	GridID string  `json:"grid_id"`
	Lat    float64 `json:"lat"`
	Lon    float64 `json:"lon"`
	Name   string  `json:"name"`
}

func (h *Handler) RegisterCamera(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher, domain.RoleResearcher) {
		return
	}
	var req registerCameraReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cam := h.c.CameraSvc.RegisterCamera(req.ID, domain.GridID(req.GridID), domain.GeoPoint{Lat: req.Lat, Lon: req.Lon}, req.Name)
	writeJSON(w, http.StatusCreated, cam)
}

type uploadImageReq struct {
	CapturedAt time.Time `json:"captured_at"`
}

func (h *Handler) UploadImage(w http.ResponseWriter, r *http.Request) {
	var req uploadImageReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.CapturedAt.IsZero() {
		req.CapturedAt = h.c.Clock.Now()
	}
	img, err := h.c.CameraSvc.UploadImage(r.PathValue("id"), req.CapturedAt)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, img)
}

type claimReq struct {
	MonitorID string `json:"monitor_id"`
}

func (h *Handler) ClaimImage(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleResearcher) {
		return
	}
	var req claimReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	img, err := h.c.CameraSvc.Claim(r.PathValue("id"), req.MonitorID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, img)
}

type verifyReq struct {
	Species   string `json:"species"`
	Note      string `json:"note"`
	MonitorID string `json:"monitor_id"`
}

func (h *Handler) VerifyImage(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleResearcher) {
		return
	}
	var req verifyReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	img, err := h.c.CameraSvc.Verify(r.PathValue("id"), req.Species, req.Note, req.MonitorID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, img)
}

func (h *Handler) ArchiveImage(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleResearcher) {
		return
	}
	img, err := h.c.CameraSvc.Archive(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, img)
}

// --- trespass ---

type reportTrespassReq struct {
	ReporterID  string  `json:"reporter_id"`
	GridID      string  `json:"grid_id"`
	Lat         float64 `json:"lat"`
	Lon         float64 `json:"lon"`
	Description string  `json:"description"`
}

func (h *Handler) ReportTrespass(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller, domain.RoleHerder) {
		return
	}
	var req reportTrespassReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e, err := h.c.TrespassSvc.Report(service.ReportTrespassInput{
		ReporterID:  req.ReporterID,
		GridID:      domain.GridID(req.GridID),
		Loc:         domain.GeoPoint{Lat: req.Lat, Lon: req.Lon},
		Description: req.Description,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

type assignReq struct {
	OfficerID string `json:"officer_id"`
}

func (h *Handler) AssignTrespass(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	var req assignReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e, err := h.c.TrespassSvc.Assign(r.PathValue("id"), req.OfficerID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (h *Handler) AssignNearestTrespass(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	e, officerID, err := h.c.TrespassSvc.AssignNearest(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"event": e, "assigned_officer": officerID})
}

func (h *Handler) ArriveTrespass(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	e, err := h.c.TrespassSvc.Arrive(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

type remediationReq struct {
	EnforcerID string    `json:"enforcer_id"`
	Content    string    `json:"content"`
	Deadline   time.Time `json:"deadline"`
}

func (h *Handler) IssueRemediation(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleEnforcer) {
		return
	}
	var req remediationReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	e, err := h.c.TrespassSvc.IssueRemediation(r.PathValue("id"), req.EnforcerID, req.Content, req.Deadline)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (h *Handler) FulfillTrespass(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleEnforcer, domain.RolePatroller) {
		return
	}
	e, err := h.c.TrespassSvc.Fulfill(r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// --- officers ---

type registerOfficerReq struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

func (h *Handler) RegisterOfficer(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	var req registerOfficerReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.c.Dispatch.RegisterOfficer(req.ID, req.Name, domain.GeoPoint{Lat: req.Lat, Lon: req.Lon})
	writeJSON(w, http.StatusCreated, map[string]string{"id": req.ID, "name": req.Name})
}

// --- offline ---

func (h *Handler) SubmitOffline(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RolePatroller) {
		return
	}
	var events []service.OfflineEvent
	if err := readJSON(r, &events); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	added := h.c.OfflineSvc.Enqueue(events)
	h.c.OfflineSvc.Process(r.Context())
	writeJSON(w, http.StatusAccepted, map[string]any{"accepted": len(added), "status": h.c.OfflineSvc.Status()})
}

func (h *Handler) OfflineStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.c.OfflineSvc.Status())
}

// --- voice ---

type voiceReq struct {
	HerderID string `json:"herder_id"`
	Content  string `json:"content"`
	AudioRef string `json:"audio_ref"`
}

func (h *Handler) SubmitVoice(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleHerder) {
		return
	}
	var req voiceReq
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	h.c.Voice.Put(&store.VoiceMessage{
		ID:        h.c.IDs.NewID("voice"),
		HerderID:  req.HerderID,
		Content:   req.Content,
		AudioRef:  req.AudioRef,
		CreatedAt: h.c.Clock.Now(),
	})
	writeJSON(w, http.StatusCreated, map[string]string{"status": "stored"})
}

// --- alerts ---

func (h *Handler) ListAlerts(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher, domain.RoleEnforcer) {
		return
	}
	if n, ok := h.c.Notifier.(interface{ Alerts() []domain.Alert }); ok {
		writeJSON(w, http.StatusOK, n.Alerts())
		return
	}
	writeJSON(w, http.StatusOK, []domain.Alert{})
}

func (h *Handler) ListVoice(w http.ResponseWriter, r *http.Request) {
	if !requireRole(w, r, domain.RoleDispatcher) {
		return
	}
	msgs := h.c.Voice.List()
	out := make([]map[string]string, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, map[string]string{
			"id":        m.ID,
			"herder_id": m.HerderID,
			"content":   m.Content,
			"audio_ref": m.AudioRef,
		})
	}
	writeJSON(w, http.StatusOK, out)
}
