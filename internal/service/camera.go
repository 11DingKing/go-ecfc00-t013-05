package service

import (
	"time"

	"qilianpatrol/internal/domain"
)

// CameraService handles infrared image capture, claim, verification, and
// archival.
type CameraService struct {
	c *Container
}

// NewCameraService builds a CameraService bound to c.
func NewCameraService(c *Container) *CameraService {
	return &CameraService{c: c}
}

// RegisterCamera registers a camera station.
func (s *CameraService) RegisterCamera(id string, grid domain.GridID, loc domain.GeoPoint, name string) *domain.CameraPoint {
	cam := &domain.CameraPoint{ID: id, GridID: grid, Loc: loc, Name: name, Active: true}
	s.c.Camera.PutCamera(cam)
	return cam
}

// UploadImage records a new infrared capture.
func (s *CameraService) UploadImage(cameraID string, capturedAt time.Time) (*domain.CameraImage, error) {
	if cameraID == "" {
		return nil, domain.ErrInvalidInput
	}
	img := domain.NewCameraImage(s.c.IDs.NewID("img"), cameraID, capturedAt)
	s.c.Camera.PutImage(img)
	return img, nil
}

// Claim lets a research monitor take ownership of an image.
func (s *CameraService) Claim(imageID, monitorID string) (*domain.CameraImage, error) {
	now := s.c.Clock.Now()
	err := s.c.Camera.MutateImage(imageID, func(img *domain.CameraImage) error {
		return img.Claim(monitorID, now)
	})
	if err != nil {
		return nil, err
	}
	img, _ := s.c.Camera.GetImage(imageID)
	return img, nil
}

// Verify records a species determination.
func (s *CameraService) Verify(imageID, species, note, monitorID string) (*domain.CameraImage, error) {
	now := s.c.Clock.Now()
	err := s.c.Camera.MutateImage(imageID, func(img *domain.CameraImage) error {
		return img.Verify(species, note, monitorID, now)
	})
	if err != nil {
		return nil, err
	}
	img, _ := s.c.Camera.GetImage(imageID)
	return img, nil
}

// Archive stores a verified or rejected image.
func (s *CameraService) Archive(imageID string) (*domain.CameraImage, error) {
	now := s.c.Clock.Now()
	err := s.c.Camera.MutateImage(imageID, func(img *domain.CameraImage) error {
		return img.Archive(now)
	})
	if err != nil {
		return nil, err
	}
	img, _ := s.c.Camera.GetImage(imageID)
	return img, nil
}

// MarkOverdue flags an image past its verification deadline and notifies.
func (s *CameraService) MarkOverdue(imageID string) bool {
	now := s.c.Clock.Now()
	flagged := false
	_ = s.c.Camera.MutateImage(imageID, func(img *domain.CameraImage) error {
		if img.MarkOverdue(now) {
			flagged = true
		}
		return nil
	})
	if flagged {
		s.c.Notifier.Notify(domain.Alert{
			Kind:     domain.AlertCameraOverdue,
			EntityID: imageID,
			Message:  "infrared image verification deadline exceeded",
			At:       now,
		})
	}
	return flagged
}
