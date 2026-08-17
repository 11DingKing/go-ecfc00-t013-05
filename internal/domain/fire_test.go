package domain

import (
	"testing"
	"time"
)

func TestFireReportTriageAndEscalate(t *testing.T) {
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	f := NewFireReport("f1", "o1", "t1", GeoPoint{Lat: 38, Lon: 100}, now)

	if err := f.Triage("bogus", "disp", now); err != ErrInvalidInput {
		t.Fatalf("invalid level: want ErrInvalidInput, got %v", err)
	}
	if err := f.Triage(FireLevelHigh, "disp", now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if f.Status != FireTriaged || f.Level != FireLevelHigh {
		t.Fatalf("status=%s level=%s", f.Status, f.Level)
	}
	// cannot triage twice
	if err := f.Triage(FireLevelLow, "disp", now); err != ErrAlreadyTriaged {
		t.Fatalf("re-triage: want ErrAlreadyTriaged, got %v", err)
	}
	// escalate then close
	if err := f.Escalate(now.Add(10 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(now.Add(20 * time.Minute)); err != nil {
		t.Fatal(err)
	}
}

func TestFireReportDuplicateClustering(t *testing.T) {
	now := time.Date(2026, 8, 16, 10, 0, 0, 0, time.UTC)
	loc := GeoPoint{Lat: 38.0, Lon: 100.0}
	f := NewFireReport("f1", "o1", "t1", loc, now)

	// same location within window -> duplicate
	if !f.IsDuplicateOf(loc, now.Add(2*time.Minute), 5*time.Minute, 500) {
		t.Fatal("same loc within window should be duplicate")
	}
	// outside time window -> not duplicate
	if f.IsDuplicateOf(loc, now.Add(10*time.Minute), 5*time.Minute, 500) {
		t.Fatal("outside time window should not be duplicate")
	}
	// far away within window -> not duplicate
	far := GeoPoint{Lat: 38.01, Lon: 100.0} // ~1.1 km north
	if f.IsDuplicateOf(far, now.Add(1*time.Minute), 5*time.Minute, 500) {
		t.Fatal("beyond radius should not be duplicate")
	}
	// closed fire never duplicates
	f.Status = FireClosed
	if f.IsDuplicateOf(loc, now, 5*time.Minute, 500) {
		t.Fatal("closed fire should not be duplicate target")
	}
}

func TestGeoPointDistance(t *testing.T) {
	a := GeoPoint{Lat: 38.0, Lon: 100.0}
	b := GeoPoint{Lat: 38.0, Lon: 100.0}
	if d := a.DistanceMeters(b); d > 1 {
		t.Fatalf("same point distance=%v", d)
	}
	// ~0.001 degree latitude ~ 111 meters
	c := GeoPoint{Lat: 38.001, Lon: 100.0}
	if d := a.DistanceMeters(c); d < 80 || d > 140 {
		t.Fatalf("lat 0.001 distance=%v want ~111m", d)
	}
}
