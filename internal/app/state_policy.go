package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/storage"
)

// statePolicy is the compactor policy for the configured retention and
// size. An unset value keeps the default. It is read at startup only.
func statePolicy(cfg config.StateConfig) storage.Policy {
	p := storage.DefaultPolicy()
	r := cfg.Retention
	if d := r.ChangesFor(); d > 0 {
		p.Retention[storage.Changes] = d
	}
	if d := r.EvidenceFor(); d > 0 {
		p.Retention[storage.Evidence] = d
	}
	if d := r.RecordingFor(); d > 0 {
		p.Retention[storage.Flight] = d
	}
	if cfg.MaxSizeMiB > 0 {
		p.SizeCap = int64(cfg.MaxSizeMiB) << 20
		p.EvidenceCap = p.SizeCap / 4
	}
	return p
}

// incidentRemember is how long a resolved incident is kept, from
// state.retention.incidents; zero keeps the default.
func incidentRemember(cfg config.StateConfig) time.Duration {
	if d := cfg.Retention.IncidentsFor(); d > 0 {
		return d
	}
	return incident.DefaultRemember
}
