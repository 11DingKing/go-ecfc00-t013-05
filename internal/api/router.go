package api

import (
	"net/http"

	"qilianpatrol/internal/service"
)

// NewRouter builds the HTTP handler tree with role and recovery middleware.
func NewRouter(c *service.Container) http.Handler {
	h := NewHandler(c)
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.Health)

	// patrol tasks
	mux.HandleFunc("POST /api/patrol-tasks", h.DispatchTask)
	mux.HandleFunc("POST /api/patrol-tasks/{id}/accept", h.AcceptTask)
	mux.HandleFunc("POST /api/patrol-tasks/{id}/start", h.StartTask)
	mux.HandleFunc("POST /api/patrol-tasks/{id}/complete", h.CompleteTask)
	mux.HandleFunc("POST /api/patrol-tasks/{id}/track", h.ReportTrack)
	mux.HandleFunc("POST /api/patrol-tasks/{id}/track/confirm", h.ConfirmTrackCallback)

	// officers
	mux.HandleFunc("POST /api/officers", h.RegisterOfficer)

	// fire
	mux.HandleFunc("POST /api/fires", h.ReportFire)
	mux.HandleFunc("POST /api/fires/{id}/triage", h.TriageFire)
	mux.HandleFunc("GET /api/fires", h.ListFires)
	mux.HandleFunc("GET /api/fires/{id}", h.GetFire)

	// cameras
	mux.HandleFunc("POST /api/cameras", h.RegisterCamera)
	mux.HandleFunc("POST /api/cameras/{id}/images", h.UploadImage)
	mux.HandleFunc("POST /api/images/{id}/claim", h.ClaimImage)
	mux.HandleFunc("POST /api/images/{id}/verify", h.VerifyImage)
	mux.HandleFunc("POST /api/images/{id}/archive", h.ArchiveImage)

	// trespass
	mux.HandleFunc("POST /api/trespass", h.ReportTrespass)
	mux.HandleFunc("POST /api/trespass/{id}/assign", h.AssignTrespass)
	mux.HandleFunc("POST /api/trespass/{id}/assign-nearest", h.AssignNearestTrespass)
	mux.HandleFunc("POST /api/trespass/{id}/arrive", h.ArriveTrespass)
	mux.HandleFunc("POST /api/trespass/{id}/remediation", h.IssueRemediation)
	mux.HandleFunc("POST /api/trespass/{id}/fulfill", h.FulfillTrespass)

	// offline
	mux.HandleFunc("POST /api/offline/submit", h.SubmitOffline)
	mux.HandleFunc("GET /api/offline/status", h.OfflineStatus)

	// voice
	mux.HandleFunc("POST /api/voice", h.SubmitVoice)
	mux.HandleFunc("GET /api/voice", h.ListVoice)

	// alerts
	mux.HandleFunc("GET /api/alerts", h.ListAlerts)

	return RecoverMiddleware(RoleMiddleware(mux))
}
