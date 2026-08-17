// Package store provides thread-safe in-memory persistence for platform
// entities. Each store serializes the cross-record operations required by the
// business rules (duplicate-dispatch prevention, fire deduplication, work-order
// grab compare-and-swap) so callers cannot observe TOCTOU races.
package store

import (
	"sync"
	"time"

	"qilianpatrol/internal/domain"
)

// PatrolStore persists patrol tasks and enforces the no-duplicate-dispatch rule.
type PatrolStore struct {
	mu    sync.Mutex
	tasks map[string]*domain.PatrolTask
}

// NewPatrolStore builds an empty PatrolStore.
func NewPatrolStore() *PatrolStore {
	return &PatrolStore{tasks: make(map[string]*domain.PatrolTask)}
}

// CreateIfNoConflict atomically inserts t unless an active task in the same grid
// with an overlapping time slot already exists.
func (s *PatrolStore) CreateIfNoConflict(t *domain.PatrolTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.tasks {
		if ex.GridID == t.GridID && ex.IsActive() && ex.Slot.Overlaps(t.Slot) {
			return domain.ErrDuplicateDispatch
		}
	}
	s.tasks[t.ID] = t
	return nil
}

// Get returns a task by id.
func (s *PatrolStore) Get(id string) (*domain.PatrolTask, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	return t, ok
}

// Mutate locks the store and applies fn to the task, serializing concurrent
// accepts/grabs on the same task.
func (s *PatrolStore) Mutate(id string, fn func(*domain.PatrolTask) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.tasks[id]
	if !ok {
		return domain.ErrNotFound
	}
	return fn(t)
}

// List returns a snapshot of all tasks.
func (s *PatrolStore) List() []*domain.PatrolTask {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.PatrolTask, 0, len(s.tasks))
	for _, t := range s.tasks {
		out = append(out, t)
	}
	return out
}

// FireStore persists fire reports and deduplicates concurrent reports.
type FireStore struct {
	mu    sync.Mutex
	fires map[string]*domain.FireReport
}

// NewFireStore builds an empty FireStore.
func NewFireStore() *FireStore {
	return &FireStore{fires: make(map[string]*domain.FireReport)}
}

// CreateOrCollaborate atomically inserts f or, if an open fire within the dedup
// window and radius already exists, records f's reporter as a collaborator on
// it. It returns whether a new fire was created and the relevant fire id.
func (s *FireStore) CreateOrCollaborate(f *domain.FireReport, window time.Duration, radius float64) (created bool, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ex := range s.fires {
		if ex.IsDuplicateOf(f.Loc, f.ReportedAt, window, radius) {
			ex.AddCollaborator(f.ReporterID, f.ReportedAt)
			return false, ex.ID
		}
	}
	s.fires[f.ID] = f
	return true, f.ID
}

// Get returns a fire by id.
func (s *FireStore) Get(id string) (*domain.FireReport, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.fires[id]
	return f, ok
}

// Mutate locks the store and applies fn to the fire.
func (s *FireStore) Mutate(id string, fn func(*domain.FireReport) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.fires[id]
	if !ok {
		return domain.ErrNotFound
	}
	return fn(f)
}

// List returns a snapshot of all fires.
func (s *FireStore) List() []*domain.FireReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.FireReport, 0, len(s.fires))
	for _, f := range s.fires {
		out = append(out, f)
	}
	return out
}

// CameraStore persists camera stations and captured images.
type CameraStore struct {
	mu     sync.Mutex
	cams   map[string]*domain.CameraPoint
	images map[string]*domain.CameraImage
}

// NewCameraStore builds an empty CameraStore.
func NewCameraStore() *CameraStore {
	return &CameraStore{cams: make(map[string]*domain.CameraPoint), images: make(map[string]*domain.CameraImage)}
}

// PutCamera upserts a camera station.
func (s *CameraStore) PutCamera(c *domain.CameraPoint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cams[c.ID] = c
}

// PutImage stores an image.
func (s *CameraStore) PutImage(c *domain.CameraImage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.images[c.ID] = c
}

// GetImage returns an image by id.
func (s *CameraStore) GetImage(id string) (*domain.CameraImage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.images[id]
	return c, ok
}

// MutateImage locks the store and applies fn to the image.
func (s *CameraStore) MutateImage(id string, fn func(*domain.CameraImage) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.images[id]
	if !ok {
		return domain.ErrNotFound
	}
	return fn(c)
}

// ListImages returns a snapshot of all images.
func (s *CameraStore) ListImages() []*domain.CameraImage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.CameraImage, 0, len(s.images))
	for _, c := range s.images {
		out = append(out, c)
	}
	return out
}

// ListCameras returns a snapshot of all camera stations.
func (s *CameraStore) ListCameras() []*domain.CameraPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.CameraPoint, 0, len(s.cams))
	for _, c := range s.cams {
		out = append(out, c)
	}
	return out
}

// TrespassStore persists trespass events.
type TrespassStore struct {
	mu     sync.Mutex
	events map[string]*domain.TrespassEvent
}

// NewTrespassStore builds an empty TrespassStore.
func NewTrespassStore() *TrespassStore {
	return &TrespassStore{events: make(map[string]*domain.TrespassEvent)}
}

// Put stores an event.
func (s *TrespassStore) Put(e *domain.TrespassEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[e.ID] = e
}

// Get returns an event by id.
func (s *TrespassStore) Get(id string) (*domain.TrespassEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[id]
	return e, ok
}

// Mutate locks the store and applies fn to the event.
func (s *TrespassStore) Mutate(id string, fn func(*domain.TrespassEvent) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.events[id]
	if !ok {
		return domain.ErrNotFound
	}
	return fn(e)
}

// List returns a snapshot of all events.
func (s *TrespassStore) List() []*domain.TrespassEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.TrespassEvent, 0, len(s.events))
	for _, e := range s.events {
		out = append(out, e)
	}
	return out
}

// TrackStore persists patrol tracks keyed by task id.
type TrackStore struct {
	mu     sync.Mutex
	tracks map[string]*domain.PatrolTrack
}

// NewTrackStore builds an empty TrackStore.
func NewTrackStore() *TrackStore {
	return &TrackStore{tracks: make(map[string]*domain.PatrolTrack)}
}

// Ensure returns the track for taskID, creating an active one if absent.
func (s *TrackStore) Ensure(taskID string, now time.Time) *domain.PatrolTrack {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.tracks[taskID]
	if !ok {
		tr = domain.NewPatrolTrack(taskID, now)
		s.tracks[taskID] = tr
	}
	return tr
}

// AppendOrCreate ensures a track exists and appends a breadcrumb.
func (s *TrackStore) AppendOrCreate(taskID string, p domain.TrackPoint) *domain.PatrolTrack {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.tracks[taskID]
	if !ok {
		tr = domain.NewPatrolTrack(taskID, p.At)
		s.tracks[taskID] = tr
	}
	tr.Append(p)
	return tr
}

// Get returns a track by task id.
func (s *TrackStore) Get(taskID string) (*domain.PatrolTrack, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.tracks[taskID]
	return tr, ok
}

// Mutate locks the store and applies fn to the track.
func (s *TrackStore) Mutate(taskID string, fn func(*domain.PatrolTrack) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tr, ok := s.tracks[taskID]
	if !ok {
		return domain.ErrNotFound
	}
	return fn(tr)
}

// List returns a snapshot of all tracks.
func (s *TrackStore) List() []*domain.PatrolTrack {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*domain.PatrolTrack, 0, len(s.tracks))
	for _, tr := range s.tracks {
		out = append(out, tr)
	}
	return out
}

// Officer is a registered patroller with a last-known location.
type Officer struct {
	ID       string
	Name     string
	Loc      domain.GeoPoint
	LastSeen time.Time
}

// OfficerStore persists patroller registrations and locations for nearest-officer
// selection on trespass events.
type OfficerStore struct {
	mu       sync.Mutex
	officers map[string]*Officer
}

// NewOfficerStore builds an empty OfficerStore.
func NewOfficerStore() *OfficerStore {
	return &OfficerStore{officers: make(map[string]*Officer)}
}

// Register upserts an officer.
func (s *OfficerStore) Register(o *Officer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.officers[o.ID] = o
}

// UpdateLocation sets an officer's last-known location.
func (s *OfficerStore) UpdateLocation(id string, loc domain.GeoPoint, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.officers[id]
	if !ok {
		return false
	}
	o.Loc = loc
	o.LastSeen = now
	return true
}

// Get returns an officer by id.
func (s *OfficerStore) Get(id string) (*Officer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.officers[id]
	return o, ok
}

// FindNearest returns the officer closest to loc, or ErrNoOfficer if none are
// registered.
func (s *OfficerStore) FindNearest(loc domain.GeoPoint) (*Officer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var best *Officer
	var bestDist float64 = -1
	for _, o := range s.officers {
		d := o.Loc.DistanceMeters(loc)
		if best == nil || d < bestDist {
			best = o
			bestDist = d
		}
	}
	if best == nil {
		return nil, domain.ErrNoOfficer
	}
	return best, nil
}

// VoiceMessage is a herder voice feedback item.
type VoiceMessage struct {
	ID        string    `json:"id"`
	HerderID  string    `json:"herder_id"`
	Content   string    `json:"content"`
	AudioRef  string    `json:"audio_ref"`
	CreatedAt time.Time `json:"created_at"`
}

// VoiceStore persists herder voice messages.
type VoiceStore struct {
	mu   sync.Mutex
	msgs map[string]*VoiceMessage
}

// NewVoiceStore builds an empty VoiceStore.
func NewVoiceStore() *VoiceStore {
	return &VoiceStore{msgs: make(map[string]*VoiceMessage)}
}

// Put stores a voice message.
func (s *VoiceStore) Put(m *VoiceMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.msgs[m.ID] = m
}

// List returns a snapshot of all voice messages ordered by insertion.
func (s *VoiceStore) List() []*VoiceMessage {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*VoiceMessage, 0, len(s.msgs))
	for _, m := range s.msgs {
		out = append(out, m)
	}
	return out
}
