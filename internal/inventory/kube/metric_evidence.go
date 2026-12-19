package kube

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Metric evidence is what the metrics backend said about an entity
// during an incident, compared with the same entity's own baseline. It
// enters the model as a note, like any other occurrence, so a recorded
// log carries it and a replay reads exactly what the live run read:
// the engine never queries a backend.
const (
	// MetricsSource is the source of metric evidence notes.
	MetricsSource = "metrics"
	// MetricEvidenceReason is the reason of every metric evidence note;
	// each signal is a topic of its own.
	MetricEvidenceReason = "MetricEvidence"
)

// Signals a metric evidence note can carry.
const (
	SignalErrors      = "errors"
	SignalLatency     = "latency"
	SignalThrottle    = "throttle"
	SignalMemory      = "memory"
	SignalRestarts    = "restarts"
	SignalConnections = "connections"
)

// MetricState is how a signal behaved in the incident window.
type MetricState string

const (
	// MetricSaturated says the signal is high in the window and was not
	// before it.
	MetricSaturated MetricState = "saturated"
	// MetricNormal says the signal was read and stayed low.
	MetricNormal MetricState = "normal"
	// MetricNoisy says the signal was already high in the baseline, so
	// its height in the window says nothing about the incident.
	MetricNoisy MetricState = "noisy"
)

// MetricEvidence is one signal of one entity.
type MetricEvidence struct {
	Signal string
	State  MetricState
	// Peak is the highest value in the incident window, Base the
	// highest value of the baseline before it.
	Peak, Base float64
	// At is the end of the window the note covers.
	At time.Time
}

// MetricEvidenceNote is the observation that records ev about id.
func MetricEvidenceNote(
	id inventory.EntityID, ev MetricEvidence,
) inventory.Observation {
	return inventory.Observation{
		Kind: inventory.Noted, Source: MetricsSource, At: ev.At,
		Entity: id, Note: inventory.Note{
			At: ev.At, FirstSeen: ev.At, Source: MetricsSource,
			Reason: MetricEvidenceReason, Topic: ev.Signal, Count: 1,
			Message: fmt.Sprintf("state=%s peak=%s base=%s", ev.State,
				formatMetric(ev.Peak), formatMetric(ev.Base)),
		},
	}
}

func formatMetric(v float64) string {
	return strconv.FormatFloat(v, 'g', 4, 64)
}

// MetricEvidenceOf reads the metric evidence among notes; any other
// note, and a note it cannot read, is skipped.
func MetricEvidenceOf(notes []inventory.Note) []MetricEvidence {
	var out []MetricEvidence
	for _, n := range notes {
		if n.Source != MetricsSource || n.Reason != MetricEvidenceReason {
			continue
		}
		if ev, ok := parseMetricEvidence(n); ok {
			out = append(out, ev)
		}
	}
	return out
}

func parseMetricEvidence(n inventory.Note) (MetricEvidence, bool) {
	ev := MetricEvidence{Signal: n.Topic, At: n.At}
	seen := map[string]bool{}
	for _, field := range strings.Fields(n.Message) {
		key, value, _ := strings.Cut(field, "=")
		if key != "state" && key != "peak" && key != "base" {
			continue
		}
		if seen[key] {
			return ev, false
		}
		seen[key] = true
		switch key {
		case "state":
			ev.State = MetricState(value)
		case "peak":
			ev.Peak = metricNumber(value)
		case "base":
			ev.Base = metricNumber(value)
		}
	}
	return ev, len(seen) == 3 && ev.Signal != "" &&
		validMetricState(ev.State) && ev.Peak >= 0 && ev.Base >= 0
}

// metricNumber reads a finite, non-negative number; anything else is
// -1, which parseMetricEvidence rejects.
func metricNumber(text string) float64 {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return -1
	}
	return v
}

func validMetricState(s MetricState) bool {
	return s == MetricSaturated || s == MetricNormal || s == MetricNoisy
}
