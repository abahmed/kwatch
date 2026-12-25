package kube

import (
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A workload can fail its callers while all its pods are ready: it
// answers slowly, waits for the CPU, for memory or for the disk, or its
// network drops packets. The kubelet measures these for every container,
// with nothing installed. A measure is compared with the same pod's
// last hour and with the workload's last week, and one that is high now
// and was not before is recorded as metric evidence about the workload.
// It is evidence only: a high measure by itself is no failure.

// Signals the kubelet measures, beside those of a metrics backend.
const (
	SignalCPUWait       = "cpu-wait"
	SignalMemoryWait    = "memory-wait"
	SignalDiskWait      = "disk-wait"
	SignalNetworkErrors = "network-errors"
)

// highMeasure is, per signal, the value below which nothing is high:
// seconds to answer a probe, the share of time work stood waiting, and
// packets lost per second.
var highMeasure = map[string]float64{
	SignalLatency:       0.5,
	SignalCPUWait:       0.4,
	SignalMemoryWait:    0.2,
	SignalDiskWait:      0.4,
	SignalNetworkErrors: 1,
}

const (
	// measureFactor is how many times its own past a high measure is.
	measureFactor = 3
	// measureRounds is the past kept, in polls. The newest recentRounds
	// are the window; what is older is the past it is compared with, and
	// fewer than minPastRounds of it say nothing.
	measureRounds = 60
	recentRounds  = 10
	minPastRounds = 5
	// usualHours is in how many hours of the last week a workload was
	// about as high before being high is its usual behaviour.
	usualHours = 3
)

// MeasureHistory remembers the high measures of each workload for a week
// (inventory.Baselines).
type MeasureHistory interface {
	AddPeak(id inventory.EntityID, m inventory.Metric, v float64, at time.Time)
	HoursAbove(id inventory.EntityID, m inventory.Metric, v float64) int
}

// measure is one reading of one signal of a pod or container.
type measure struct {
	pod    inventory.EntityID
	part   string
	signal string
	value  float64
}

// measureKey is what one past belongs to.
type measureKey struct {
	pod          inventory.EntityID
	part, signal string
}

// measureLog holds the past measures of every pod. Nodes are polled at
// the same time.
type measureLog struct {
	mu   sync.Mutex
	past map[measureKey]*pastMeasures
}

// pastMeasures are the measures of one key, one per poll, oldest first.
type pastMeasures struct {
	values []float32
	seen   time.Time
}

func newMeasureLog() *measureLog {
	return &measureLog{past: map[measureKey]*pastMeasures{}}
}

// add records r and returns the evidence it makes: a measure that is
// high now and was not before.
func (l *measureLog) add(r measure, now time.Time) (MetricEvidence, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := measureKey{r.pod, r.part, r.signal}
	past := l.past[key]
	if past == nil {
		past = &pastMeasures{}
		l.past[key] = past
	}
	past.seen = now
	past.values = append(past.values, float32(r.value))
	if over := len(past.values) - measureRounds; over > 0 {
		past.values = append(past.values[:0], past.values[over:]...)
	}
	older := past.values[:max(0, len(past.values)-recentRounds)]
	if len(older) < minPastRounds || r.value < highMeasure[r.signal] {
		return MetricEvidence{}, false
	}
	base := 0.0
	for _, v := range older {
		base = max(base, float64(v))
	}
	return MetricEvidence{Signal: r.signal, State: MetricSaturated,
		Peak: r.value, Base: base, At: now}, r.value >= measureFactor*base
}

// forgetBefore drops what was last read before cutoff.
func (l *measureLog) forgetBefore(cutoff time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, past := range l.past {
		if past.seen.Before(cutoff) {
			delete(l.past, key)
		}
	}
}

// measureNotes records the measures of one poll and returns the evidence
// they make about the pods' workloads, one note per workload and signal:
// its highest.
func (p *StatsPoller) measureNotes(
	measures []measure, now time.Time,
) []inventory.Observation {
	if p.cfg.Owner == nil {
		return nil
	}
	highest := map[measureKey]MetricEvidence{}
	var order []measureKey
	for _, r := range measures {
		ev, high := p.measures.add(r, now)
		if ev.Signal == "" {
			continue
		}
		workload := p.cfg.Owner(r.pod)
		usual := p.usuallyHigh(workload, ev, now)
		key := measureKey{pod: workload, signal: r.signal}
		old, seen := highest[key]
		if !high || usual || (seen && old.Peak >= ev.Peak) {
			continue
		}
		if !seen {
			order = append(order, key)
		}
		highest[key] = ev
	}
	out := make([]inventory.Observation, 0, len(order))
	for _, key := range order {
		out = append(out, MetricEvidenceNote(key.pod, highest[key]))
	}
	return out
}

// usuallyHigh reports a workload that was about as high in several hours
// of the last week, and remembers this one.
func (p *StatsPoller) usuallyHigh(
	workload inventory.EntityID, ev MetricEvidence, now time.Time,
) bool {
	if p.cfg.Measures == nil {
		return false
	}
	metric := inventory.PeakMetric(ev.Signal)
	p.cfg.Measures.AddPeak(workload, metric, ev.Peak, now)
	return p.cfg.Measures.HoursAbove(workload, metric,
		ev.Peak/measureFactor) >= usualHours
}
