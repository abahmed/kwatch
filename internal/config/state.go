package config

import (
	"fmt"
	"strings"
	"time"
)

// Bounds for the state retention settings. The defaults live in
// internal/storage and internal/incident; an empty or zero setting keeps
// them. The ranges keep a typo from erasing history within the hour or
// from filling the volume.
const (
	minRetention          = time.Hour
	maxIncidentRetention  = 90 * 24 * time.Hour
	minChangeRetention    = 24 * time.Hour
	maxChangeRetention    = 30 * 24 * time.Hour
	maxEvidenceRetention  = 90 * 24 * time.Hour
	maxRecordingRetention = 14 * 24 * time.Hour
	minStateMaxSizeMiB    = 256
	maxStateMaxSizeMiB    = 16384
)

// StateConfig tunes how long kwatch keeps history in its state file and
// how large that file may grow. It is read at startup: a KwatchConfig
// cannot change it, and a change in the mounted file needs a restart.
type StateConfig struct {
	// Retention is how long each kind of history stays, as Go durations
	// ("168h"). Empty keeps the default.
	Retention StateRetention `yaml:"retention"`

	// MaxSizeMiB is the logical size the state file is kept under, in
	// MiB, between 256 and 16384. The timeline, change and flight
	// recording caps follow it in proportion: 1024 keeps twice their
	// default bytes. The file may reach a quarter more before it is
	// rewritten, and a rewrite needs the same space again, so keep it
	// at or under a quarter of the volume. Zero keeps the default, 512.
	MaxSizeMiB int `yaml:"maxSizeMiB"`

	// Encryption encrypts the state file's values at rest.
	Encryption StateEncryption `yaml:"encryption"`
}

// StateEncryption turns on encryption of the state file at rest.
type StateEncryption struct {
	// Enabled seals every value in the state file with AES-256-GCM.
	// The key lives in the Kubernetes Secret kwatch-state-key in kwatch's
	// namespace, never on the state volume. Turning it on encrypts the
	// existing file during the next compaction pass; turning it off
	// writes the values back plain, which needs the key still in the
	// Secret. Default false. Needs a restart.
	Enabled bool `yaml:"enabled"`
}

// StateRetention holds the per-kind retention durations.
type StateRetention struct {
	// Incidents is how long a resolved incident is kept after it
	// resolved, between 1h and 2160h (90 days). Default 168h.
	Incidents string `yaml:"incidents"`
	// Changes is how long change records are kept, between 24h and
	// 720h. Default 168h.
	Changes string `yaml:"changes"`
	// Evidence is accepted and checked (between 1h and 2160h) so older
	// configs still load, but it changes nothing: an incident's log
	// excerpts and termination messages are part of its record and stay
	// as long as the incident (Incidents).
	Evidence string `yaml:"evidence"`
	// Recording is how long the flight recording is kept, between 1h
	// and 336h. Default 48h.
	Recording string `yaml:"recording"`
}

// retentionDuration parses a retention setting; empty or invalid is
// zero, which callers read as the default (validation reports invalid).
func retentionDuration(raw string) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// IncidentsFor is the resolved-incident retention, or zero for the default.
func (r StateRetention) IncidentsFor() time.Duration {
	return retentionDuration(r.Incidents)
}

// ChangesFor is the change retention, or zero for the default.
func (r StateRetention) ChangesFor() time.Duration {
	return retentionDuration(r.Changes)
}

// EvidenceFor is the evidence retention, or zero for the default.
func (r StateRetention) EvidenceFor() time.Duration {
	return retentionDuration(r.Evidence)
}

// RecordingFor is the flight recording retention, or zero for the
// default.
func (r StateRetention) RecordingFor() time.Duration {
	return retentionDuration(r.Recording)
}

func checkRetention(
	name, raw string, lo, hi time.Duration,
) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("state.retention.%s %q is not a duration "+
			"such as \"168h\"", name, raw)
	}
	if d < lo || d > hi {
		return fmt.Errorf("state.retention.%s must be between %s and %s",
			name, lo, hi)
	}
	return nil
}

// validateState checks the state retention and size settings.
func validateState(cfg *Config) []error {
	r := cfg.State.Retention
	var errs []error
	for _, e := range []error{
		checkRetention("incidents", r.Incidents,
			minRetention, maxIncidentRetention),
		checkRetention("changes", r.Changes,
			minChangeRetention, maxChangeRetention),
		checkRetention("evidence", r.Evidence,
			minRetention, maxEvidenceRetention),
		checkRetention("recording", r.Recording,
			minRetention, maxRecordingRetention),
	} {
		if e != nil {
			errs = append(errs, e)
		}
	}
	if m := cfg.State.MaxSizeMiB; m != 0 &&
		(m < minStateMaxSizeMiB || m > maxStateMaxSizeMiB) {
		errs = append(errs, fmt.Errorf(
			"state.maxSizeMiB must be 0 (default) or between %d and %d",
			minStateMaxSizeMiB, maxStateMaxSizeMiB))
	}
	return errs
}
