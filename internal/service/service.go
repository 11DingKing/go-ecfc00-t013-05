// Package service orchestrates domain logic across stores, implementing the
// application use cases for dispatch, fire triage, camera verification, trespass
// handling, and offline replay with retry.
package service

import (
	"time"

	"qilianpatrol/internal/domain"
	"qilianpatrol/internal/store"
)

// Config holds tunable thresholds consumed by services and workers.
type Config struct {
	HTTPAddr                string
	TickInterval            time.Duration
	FireTriageTimeout       time.Duration
	TrackInterruptThreshold time.Duration
	CameraVerifyDeadline    time.Duration
	TrespassAssignDeadline  time.Duration
	FireDedupWindow         time.Duration
	FireDedupRadius         float64
	OfflineMaxRetry         int
	OfflineRetryBackoff     time.Duration
}

// Container wires stores, services, and shared dependencies together.
type Container struct {
	Config   Config
	Clock    domain.Clock
	IDs      domain.IDGenerator
	Notifier domain.Notifier

	Patrol   *store.PatrolStore
	Fire     *store.FireStore
	Camera   *store.CameraStore
	Trespass *store.TrespassStore
	Track    *store.TrackStore
	Officer  *store.OfficerStore
	Voice    *store.VoiceStore

	Dispatch    *DispatchService
	FireSvc     *FireService
	CameraSvc   *CameraService
	TrespassSvc *TrespassService
	OfflineSvc  *OfflineService
}

// NewContainer builds a fully wired container.
func NewContainer(cfg Config, clock domain.Clock, ids domain.IDGenerator, notifier domain.Notifier) *Container {
	c := &Container{
		Config:   cfg,
		Clock:    clock,
		IDs:      ids,
		Notifier: notifier,
		Patrol:   store.NewPatrolStore(),
		Fire:     store.NewFireStore(),
		Camera:   store.NewCameraStore(),
		Trespass: store.NewTrespassStore(),
		Track:    store.NewTrackStore(),
		Officer:  store.NewOfficerStore(),
		Voice:    store.NewVoiceStore(),
	}
	c.Dispatch = NewDispatchService(c)
	c.FireSvc = NewFireService(c)
	c.CameraSvc = NewCameraService(c)
	c.TrespassSvc = NewTrespassService(c)
	c.OfflineSvc = NewOfflineService(c)
	return c
}
