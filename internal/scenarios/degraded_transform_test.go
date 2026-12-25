package scenarios

import (
	"hash/fnv"
	"math/rand"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// The degraded-input harness replays a committed scenario as kwatch
// would have seen it when Kubernetes loses data: events that expired or
// were merged, a watch that dropped, a start that came late, a kind it
// may not list. The honesty invariant (degraded_test.go) lets kwatch
// become less sure, but never wrong. This file holds what every
// transform shares; the transforms live in the degraded_*_test.go files.

// degradation is one input loss applied to a scenario: the log kwatch
// would have seen, how its start is signalled, and the kinds it cannot
// list.
type degradation struct {
	// family names the loss for the known list: one line per scenario
	// and family. label tells the variants of a family apart.
	family, label string
	log           replay.Log
	opts          replay.Options
	hidden        []inventory.Kind
}

// degradeInput is what a transform gets: the committed log and label,
// their undegraded replay, and a random source seeded from the label,
// so a run is reproducible.
type degradeInput struct {
	log  replay.Log
	e    expectation
	base replay.Result
	rng  *rand.Rand
}

// edit is a changed entry list and how many entries it changed.
type edit struct {
	entries []replay.Entry
	changed int
}

// variant builds one degradation of the scenario from an edit. An edit
// that changed nothing yields no degradation, as replaying the
// unchanged scenario again proves nothing.
func (in degradeInput) variant(
	family, label string, ed edit,
) []degradation {
	if ed.changed == 0 {
		return nil
	}
	log := in.log
	log.Entries = ed.entries
	return []degradation{{
		family: family, label: label, log: log,
		opts:   in.e.options(in.log.Start),
		hidden: in.e.hiddenKinds(),
	}}
}

// staleVariant is variant for a loss the engine can tell about: the
// degradation carries the window in which its watches were stale.
func (in degradeInput) staleVariant(
	family, label string, ed edit, w *replay.StaleWindow,
) []degradation {
	out := in.variant(family, label, ed)
	for i := range out {
		out[i].opts.Stale = w
	}
	return out
}

// degrader is one family of transforms.
type degrader struct {
	name  string
	apply func(in degradeInput) []degradation
}

// degraders lists every transform family. Each family gets its own
// random source, so adding one does not change the others.
func degraders() []degrader {
	return []degrader{
		{"expiry", expiryDegradations},
		{"aggregation", aggregationDegradations},
		{"spam-filter", spamDegradations},
		{"late-start", lateStartDegradations},
		{"watch-gap", watchGapDegradations},
		{"forbidden", forbiddenDegradations},
		{noiseNodeFamily, noiseNodeDegradations},
		{noisePodFamily, noisePodDegradations},
		{noiseNeighbourClass, noiseNeighbourDegradations},
	}
}

// degradationsOf lists every degradation of one scenario. The set is
// fixed by the scenario alone, whatever the sampling mode.
func degradationsOf(
	log replay.Log, e expectation, base replay.Result,
) []degradation {
	var out []degradation
	for _, d := range degraders() {
		in := degradeInput{log: log, e: e, base: base,
			rng: seededRand(e.Name, d.name)}
		out = append(out, d.apply(in)...)
	}
	return out
}

// seededRand returns a source seeded from the scenario and the family.
func seededRand(name, family string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(name + "/" + family))
	return rand.New(rand.NewSource(int64(h.Sum64())))
}

// firstFailure is when the scenario first shows a warning event, or its
// start when it shows none.
func firstFailure(log replay.Log) time.Time {
	for _, en := range log.Entries {
		o := en.Observation
		if o.Kind == inventory.Noted && o.Note.Warning {
			return en.At
		}
	}
	return log.Start
}

// lastAt is the time of the last entry, or the start of an empty log.
func lastAt(log replay.Log) time.Time {
	if n := len(log.Entries); n > 0 {
		return log.Entries[n-1].At
	}
	return log.Start
}

// seriesKey names one series of events: what the recorder counts as the
// same occurrence repeating.
type seriesKey struct {
	entity                inventory.EntityID
	source, reason, topic string
}

func seriesOf(o inventory.Observation) seriesKey {
	return seriesKey{entity: o.Entity, source: o.Note.Source,
		reason: o.Note.Reason, topic: o.Note.Topic}
}

// isNote reports a Kubernetes event note. Metric evidence is a note
// too, but it comes from the metrics backend, so losing events does not
// lose it.
func isNote(en replay.Entry) bool {
	return en.Observation.Kind == inventory.Noted &&
		en.Observation.Source != kube.MetricsSource
}
