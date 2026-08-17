package domain

import "time"

// ImageStatus enumerates infrared image lifecycle states.
type ImageStatus string

const (
	ImageCaptured ImageStatus = "captured"
	ImageClaimed  ImageStatus = "claimed"
	ImageVerified ImageStatus = "verified"
	ImageRejected ImageStatus = "rejected"
	ImageArchived ImageStatus = "archived"
	ImageOverdue  ImageStatus = "overdue"
)

// CameraPoint is a deployed infrared camera station.
type CameraPoint struct {
	ID     string   `json:"id"`
	GridID GridID   `json:"grid_id"`
	Loc    GeoPoint `json:"loc"`
	Name   string   `json:"name"`
	Active bool     `json:"active"`
}

// CameraImage is a single infrared capture awaiting species verification.
type CameraImage struct {
	ID         string      `json:"id"`
	CameraID   string      `json:"camera_id"`
	CapturedAt time.Time   `json:"captured_at"`
	Status     ImageStatus `json:"status"`
	ClaimedBy  string      `json:"claimed_by"`
	ClaimedAt  time.Time   `json:"claimed_at"`
	VerifiedAt time.Time   `json:"verified_at"`
	VerifiedBy string      `json:"verified_by"`
	Species    string      `json:"species"`
	Note       string      `json:"note"`
	ArchivedAt time.Time   `json:"archived_at"`
}

// NewCameraImage builds an image in the captured state.
func NewCameraImage(id, cameraID string, capturedAt time.Time) *CameraImage {
	return &CameraImage{
		ID:         id,
		CameraID:   cameraID,
		CapturedAt: capturedAt,
		Status:     ImageCaptured,
	}
}

// Claim lets a research monitor take ownership of a captured image.
func (c *CameraImage) Claim(monitorID string, now time.Time) error {
	if c.Status != ImageCaptured {
		if c.Status == ImageClaimed && c.ClaimedBy == monitorID {
			return nil
		}
		return ErrAlreadyClaimed
	}
	c.Status = ImageClaimed
	c.ClaimedBy = monitorID
	c.ClaimedAt = now
	return nil
}

// Verify records a species determination. Any researcher may verify a claimed or
// still-captured image.
func (c *CameraImage) Verify(species, note, verifiedBy string, now time.Time) error {
	if c.Status != ImageClaimed && c.Status != ImageCaptured {
		return ErrInvalidTransition
	}
	c.Status = ImageVerified
	c.Species = species
	c.Note = note
	c.VerifiedBy = verifiedBy
	c.VerifiedAt = now
	return nil
}

// Reject marks an image as not containing a valid subject.
func (c *CameraImage) Reject(verifiedBy, note string, now time.Time) error {
	if c.Status != ImageClaimed && c.Status != ImageCaptured {
		return ErrInvalidTransition
	}
	c.Status = ImageRejected
	c.VerifiedBy = verifiedBy
	c.Note = note
	c.VerifiedAt = now
	return nil
}

// Archive stores a verified or rejected image for the record.
func (c *CameraImage) Archive(now time.Time) error {
	if c.Status != ImageVerified && c.Status != ImageRejected {
		return ErrInvalidTransition
	}
	c.Status = ImageArchived
	c.ArchivedAt = now
	return nil
}

// MarkOverdue flags an unverified image as overdue. Returns true if newly set.
func (c *CameraImage) MarkOverdue(now time.Time) bool {
	if c.Status == ImageCaptured || c.Status == ImageClaimed {
		c.Status = ImageOverdue
		return true
	}
	return false
}
