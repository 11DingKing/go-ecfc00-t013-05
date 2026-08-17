// Package config loads platform configuration from a JSON file and environment
// variables. Durations are expressed as strings ("15m", "48h") in configuration
// files and converted to time.Duration for internal use.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// Duration is a JSON-friendly wrapper around time.Duration that accepts both a
// duration string ("30s") and a raw nanosecond count.
type Duration time.Duration

// UnmarshalJSON implements json.Unmarshaler for Duration.
func (d *Duration) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		v, err := time.ParseDuration(s)
		if err != nil {
			return fmt.Errorf("invalid duration %q: %w", s, err)
		}
		*d = Duration(v)
		return nil
	}
	var n int64
	if err := json.Unmarshal(b, &n); err != nil {
		return fmt.Errorf("duration must be string or number: %w", err)
	}
	*d = Duration(n)
	return nil
}

// MarshalJSON implements json.Marshaler for Duration.
func (d Duration) MarshalJSON() ([]byte, error) {
	return json.Marshal(time.Duration(d).String())
}

// Config holds all tunable platform parameters.
type Config struct {
	HTTPAddr                string   `json:"http_addr"`
	TickInterval            Duration `json:"tick_interval"`
	FireTriageTimeout       Duration `json:"fire_triage_timeout"`
	TrackInterruptThreshold Duration `json:"track_interrupt_threshold"`
	CameraVerifyDeadline    Duration `json:"camera_verify_deadline"`
	TrespassAssignDeadline  Duration `json:"trespass_assign_deadline"`
	FireDedupWindow         Duration `json:"fire_dedup_window"`
	FireDedupRadius         float64  `json:"fire_dedup_radius"`
	OfflineMaxRetry         int      `json:"offline_max_retry"`
	OfflineRetryBackoff     Duration `json:"offline_retry_backoff"`
}

// Default returns production defaults matching the business rules.
func Default() Config {
	return Config{
		HTTPAddr:                ":59596",
		TickInterval:            Duration(30 * time.Second),
		FireTriageTimeout:       Duration(15 * time.Minute),
		TrackInterruptThreshold: Duration(30 * time.Minute),
		CameraVerifyDeadline:    Duration(48 * time.Hour),
		TrespassAssignDeadline:  Duration(2 * time.Hour),
		FireDedupWindow:         Duration(5 * time.Minute),
		FireDedupRadius:         500,
		OfflineMaxRetry:         3,
		OfflineRetryBackoff:     Duration(5 * time.Second),
	}
}

// Load reads a JSON config file at path (if it exists) onto the defaults and
// then applies environment-variable overrides. A missing file is not an error.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		data, err := os.ReadFile(path)
		switch {
		case err == nil:
			if err := json.Unmarshal(data, &cfg); err != nil {
				return cfg, fmt.Errorf("parse config %s: %w", path, err)
			}
		case os.IsNotExist(err):
			// keep defaults
		default:
			return cfg, fmt.Errorf("read config %s: %w", path, err)
		}
	}
	if v := os.Getenv("HTTP_ADDR"); v != "" {
		cfg.HTTPAddr = v
	}
	if v := os.Getenv("TICK_INTERVAL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.TickInterval = Duration(d)
		}
	}
	if v := os.Getenv("FIRE_TRIAGE_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			cfg.FireTriageTimeout = Duration(d)
		}
	}
	return cfg, nil
}
