package kube

import (
	"fmt"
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
	got := 0
	for _, field := range strings.Fields(n.Message) {
		key, value, _ := strings.Cut(field, "=")
		switch key {
		case "state":
			ev.State = MetricState(value)
			got++
		case "peak":
			ev.Peak, got = metricNumber(value, got)
		case "base":
			ev.Base, got = metricNumber(value, got)
		}
	}
	return ev, got == 3 && ev.Signal != "" && validMetricState(ev.State)
}

func metricNumber(text string, got int) (float64, int) {
	v, err := strconv.ParseFloat(text, 64)
	if err != nil || v != v || v < 0 {
		return 0, got
	}
	return v, got + 1
}

func validMetricState(s MetricState) bool {
	return s == MetricSaturated || s == MetricNormal || s == MetricNoisy
}
