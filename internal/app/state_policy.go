package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/storage"
)

// statePolicy is the compactor policy for the configured retention and
// size. An unset value keeps the default. It is read at startup only.
// state.retention.evidence is still applied, but nothing writes the
// evidence bucket: an incident's evidence is part of its record.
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
		size := int64(cfg.MaxSizeMiB) << 20
		p.SizeCap = size
		p.EvidenceCap = scaledCap(p.EvidenceCap, size)
		p.TimelineCap = scaledCap(p.TimelineCap, size)
		p.ChangesCap = scaledCap(p.ChangesCap, size)
		p.FlightCap = scaledCap(p.FlightCap, size)
	}
	return p
}

// scaledCap is a default class cap in proportion to the configured
// store size: twice the default size keeps twice the bytes of history.
// The largest size and cap (16 GiB, 64 MiB) multiply well within int64.
func scaledCap(def, size int64) int64 {
	return def * size / storage.DefaultSizeCap
}

// incidentRemember is how long a resolved incident is kept, from
// state.retention.incidents; zero keeps the default.
func incidentRemember(cfg config.StateConfig) time.Duration {
	if d := cfg.Retention.IncidentsFor(); d > 0 {
		return d
	}
	return incident.DefaultRemember
}
