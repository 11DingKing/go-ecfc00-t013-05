package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLoadRejectsUnparseableDuration feeds Load a config file whose duration
// field cannot be parsed. Load must report the bad value instead of quietly
// handing back a config the platform would run with. Valid string durations,
// raw nanosecond numbers and a missing file keep working.
func TestLoadRejectsUnparseableDuration(t *testing.T) {
	t.Setenv("HTTP_ADDR", "")
	t.Setenv("TICK_INTERVAL", "")
	t.Setenv("FIRE_TRIAGE_TIMEOUT", "")

	dir := t.TempDir()

	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"fire_triage_timeout":"15min"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(bad)
	if err == nil {
		t.Fatalf("Load accepted an unparseable duration; fire_triage_timeout came back as %v",
			time.Duration(cfg.FireTriageTimeout))
	}

	good := filepath.Join(dir, "good.json")
	if err := os.WriteFile(good, []byte(`{"fire_triage_timeout":"20m","tick_interval":1500000000}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = Load(good)
	if err != nil {
		t.Fatalf("Load a valid config: %v", err)
	}
	if got := time.Duration(cfg.FireTriageTimeout); got != 20*time.Minute {
		t.Fatalf("fire_triage_timeout = %v, want 20m", got)
	}
	if got := time.Duration(cfg.TickInterval); got != 1500*time.Millisecond {
		t.Fatalf("tick_interval = %v, want 1.5s", got)
	}
	if got := time.Duration(cfg.TrackInterruptThreshold); got != 30*time.Minute {
		t.Fatalf("unset field track_interrupt_threshold = %v, want the 30m default", got)
	}

	def, err := Load(filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatalf("a missing file must not be an error: %v", err)
	}
	if got := time.Duration(def.FireTriageTimeout); got != 15*time.Minute {
		t.Fatalf("default fire_triage_timeout = %v, want 15m", got)
	}
}
