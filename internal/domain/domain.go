// Package domain defines the core entities, state machines, and value objects
// for the Qilian Mountain protection coordination platform. Domain types are
// pure: state transitions accept an explicit time instant so logic stays
// deterministic and testable without real clocks.
package domain

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"math"
	"sync"
	"time"
)

// --- Roles ---

// Role identifies a platform user category.
type Role string

const (
	RolePatroller  Role = "patroller"
	RoleDispatcher Role = "dispatcher"
	RoleEnforcer   Role = "enforcer"
	RoleResearcher Role = "researcher"
	RoleHerder     Role = "herder"
)

// Valid reports whether r is a recognized role.
func (r Role) Valid() bool {
	switch r {
	case RolePatroller, RoleDispatcher, RoleEnforcer, RoleResearcher, RoleHerder:
		return true
	}
	return false
}

// --- Geo ---

// GeoPoint is a WGS84 latitude/longitude pair.
type GeoPoint struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// DistanceMeters returns the great-circle distance between two points in meters.
func (p GeoPoint) DistanceMeters(o GeoPoint) float64 {
	const earthRadius = 6371000.0
	lat1 := p.Lat * math.Pi / 180
	lat2 := o.Lat * math.Pi / 180
	dLat := (o.Lat - p.Lat) * math.Pi / 180
	dLon := (o.Lon - p.Lon) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1)*math.Cos(lat2)*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadius * c
}

// --- TimeSlot ---

// TimeSlot is a half-open [Start, End) time interval.
type TimeSlot struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// Overlaps reports whether two half-open intervals intersect.
func (s TimeSlot) Overlaps(o TimeSlot) bool {
	return s.Start.Before(o.End) && o.Start.Before(s.End)
}

// Valid reports whether the slot has a positive duration.
func (s TimeSlot) Valid() bool {
	return s.Start.Before(s.End)
}

// GridID identifies a patrol grid cell.
type GridID string

// --- Collaborator trace ---

// CollaboratorTrace records an officer who arrived after the primary holder on a
// contested work order or fire report.
type CollaboratorTrace struct {
	OfficerID string    `json:"officer_id"`
	At        time.Time `json:"at"`
	Reason    string    `json:"reason"`
}

// --- Clock ---

// Clock abstracts time reading so services and workers can be tested with a
// controllable clock.
type Clock interface {
	Now() time.Time
}

// RealClock returns the wall-clock time.
type RealClock struct{}

// Now implements Clock.
func (RealClock) Now() time.Time { return time.Now() }

// FakeClock is a controllable clock for tests.
type FakeClock struct {
	mu  sync.Mutex
	now time.Time
}

// NewFakeClock builds a FakeClock anchored at t.
func NewFakeClock(t time.Time) *FakeClock { return &FakeClock{now: t} }

// Now implements Clock.
func (f *FakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Advance moves the fake clock forward by d.
func (f *FakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

// Set moves the fake clock to an exact instant.
func (f *FakeClock) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = t
}

// --- ID generation ---

// IDGenerator produces unique identifiers prefixed by entity kind.
type IDGenerator interface {
	NewID(prefix string) string
}

// RandIDGenerator uses crypto/rand to produce hex identifiers.
type RandIDGenerator struct{}

// NewID implements IDGenerator.
func (RandIDGenerator) NewID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}

// --- Alerts / Notifier ---

// AlertKind enumerates platform alert categories.
type AlertKind string

const (
	AlertFireEscalation     AlertKind = "fire_escalation"
	AlertTrackInterruption  AlertKind = "track_interruption"
	AlertCameraOverdue      AlertKind = "camera_overdue"
	AlertTrespassEscalation AlertKind = "trespass_escalation"
	AlertOfflineFailure     AlertKind = "offline_failure"
)

// Alert is an out-of-band notification produced by background workers or the
// offline retry path.
type Alert struct {
	Kind     AlertKind `json:"kind"`
	EntityID string    `json:"entity_id"`
	Message  string    `json:"message"`
	At       time.Time `json:"at"`
}

// Notifier sinks alerts for inspection or downstream delivery.
type Notifier interface {
	Notify(Alert)
}

// MemNotifier is an in-memory Notifier that retains alerts for later inspection.
type MemNotifier struct {
	mu     sync.Mutex
	alerts []Alert
}

// NewMemNotifier builds an empty MemNotifier.
func NewMemNotifier() *MemNotifier { return &MemNotifier{} }

// Notify implements Notifier.
func (n *MemNotifier) Notify(a Alert) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.alerts = append(n.alerts, a)
}

// Alerts returns a copy of all recorded alerts.
func (n *MemNotifier) Alerts() []Alert {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]Alert, len(n.alerts))
	copy(out, n.alerts)
	return out
}

// --- Errors ---

var (
	ErrNotFound          = errors.New("entity not found")
	ErrInvalidTransition = errors.New("invalid state transition")
	ErrDuplicateDispatch = errors.New("duplicate patrol task in same grid and time slot")
	ErrTaskLocked        = errors.New("task already accepted by another officer")
	ErrAlreadyTriaged    = errors.New("fire already triaged")
	ErrDeadlineExceeded  = errors.New("deadline exceeded")
	ErrAlreadyClaimed    = errors.New("image already claimed by another monitor")
	ErrAlreadyAssigned   = errors.New("trespass event already assigned")
	ErrInvalidInput      = errors.New("invalid input")
	ErrConflict          = errors.New("conflicting operation")
	ErrNoOfficer         = errors.New("no registered officer nearby")
)

// AbsDuration returns the absolute value of d.
func AbsDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}
