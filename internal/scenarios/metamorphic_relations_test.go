package scenarios

import (
	"math/rand/v2"
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

// metaVariant is a transformed log and how to read its verdict: back
// maps names to the original ones.
type metaVariant struct {
	log  replay.Log
	back func(string) string
}

// metaRelation transforms a scenario's log. The verdict of the
// transformed run must equal the original's. apply reports false when
// the relation has nothing to change in this log.
type metaRelation struct {
	name  string
	apply func(r *rand.Rand, log replay.Log) (metaVariant, bool, error)
}

func metaIdentity(s string) string { return s }

// metaRelations are the relations every scenario is run through.
func metaRelations() []metaRelation {
	return []metaRelation{
		{"permute", relPermute},
		{"rename", relRename},
		{"shift", relShift},
		{"duplicate", relDuplicate},
		{"resync", relResync},
		{"noise", relNoise},
	}
}

// relPermute shuffles the observations that share one timestamp, which
// the engine receives as one batch. Observations about the same entity
// keep their order, and so does a batch with a removal: a removal and
// the observation it makes void do not commute.
func relPermute(
	r *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	out := make([]replay.Entry, 0, len(log.Entries))
	changed := false
	for i := 0; i < len(log.Entries); {
		j := i + 1
		for j < len(log.Entries) &&
			log.Entries[j].At.Equal(log.Entries[i].At) {
			j++
		}
		group := log.Entries[i:j]
		if shuffled, ok := metaShuffle(r, group); ok {
			group, changed = shuffled, true
		}
		out = append(out, group...)
		i = j
	}
	v := metaVariant{log: replay.Log{Start: log.Start, Entries: out},
		back: metaIdentity}
	return v, changed, nil
}

// metaShuffle interleaves the per-entity queues of one batch at random.
func metaShuffle(
	r *rand.Rand, group []replay.Entry,
) ([]replay.Entry, bool) {
	if len(group) < 2 {
		return nil, false
	}
	queues := map[string][]replay.Entry{}
	for _, entry := range group {
		if entry.Observation.Kind == inventory.Gone {
			return nil, false
		}
		key := entry.Observation.Entity.String()
		queues[key] = append(queues[key], entry)
	}
	keys := make([]string, 0, len(queues))
	for key := range queues {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]replay.Entry, 0, len(group))
	for len(keys) > 0 {
		i := r.IntN(len(keys))
		q := queues[keys[i]]
		out, queues[keys[i]] = append(out, q[0]), q[1:]
		if len(q) == 1 {
			keys = append(keys[:i], keys[i+1:]...)
		}
	}
	return out, true
}

// relRename renames every namespace and the objects in them.
func relRename(
	_ *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	out, back, err := renameLog(log)
	if err != nil || back == nil {
		return metaVariant{}, false, err
	}
	return metaVariant{log: out, back: back}, true, nil
}

// metaShiftTargets are the instants a shifted log starts just before:
// a daylight saving change in the United States and in Europe, in both
// directions. Seen as local time, the hour then repeats or is skipped.
var metaShiftTargets = []time.Time{
	time.Date(2027, 3, 14, 6, 50, 0, 0, time.UTC),
	time.Date(2026, 11, 1, 5, 50, 0, 0, time.UTC),
	time.Date(2027, 3, 28, 0, 50, 0, 0, time.UTC),
	time.Date(2027, 10, 31, 0, 50, 0, 0, time.UTC),
}

// relShift moves every time by one constant: a plain amount, a move
// that puts the log's start just before midnight, or one that puts it
// just before a daylight saving change.
func relShift(
	r *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	var to time.Time
	switch r.IntN(3) {
	case 0:
		to = log.Start.Add(time.Duration(r.Int64N(400*24)-100*24) * time.Hour)
		to = to.Add(time.Duration(r.Int64N(3600)) * time.Second)
	case 1:
		day := log.Start.Add(time.Duration(1+r.IntN(300)) * 24 * time.Hour)
		to = day.Truncate(24 * time.Hour).Add(-time.Duration(
			1+r.IntN(10)) * time.Minute)
	default:
		to = metaShiftTargets[r.IntN(len(metaShiftTargets))].
			Add(time.Duration(r.IntN(20)) * time.Minute)
	}
	out, err := shiftLog(log, to.Sub(log.Start))
	return metaVariant{log: out, back: metaIdentity}, true, err
}

// metaResendable are the observation kinds an informer resync or a
// relist delivers again. A change is not one of them: the source
// derives it from a difference, and a resync has none.
func metaResendable(k inventory.ObservationKind) bool {
	return k == inventory.Observed || k == inventory.Related ||
		k == inventory.Noted || k == inventory.Gone
}

// relDuplicate delivers about half of the observations twice in a row.
func relDuplicate(
	r *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	var out []replay.Entry
	changed := false
	for _, entry := range log.Entries {
		out = append(out, entry)
		if metaResendable(entry.Observation.Kind) && r.IntN(2) == 0 {
			out, changed = append(out, entry), true
		}
	}
	v := metaVariant{log: replay.Log{Start: log.Start, Entries: out},
		back: metaIdentity}
	return v, changed, nil
}

// relResync delivers some observed objects and relations again a few
// seconds later with the state they had, as a relist does. A copy is
// only made when nothing else is reported about the entity before it,
// and not past the last entry: an older state delivered late would
// replace a newer one, which no informer does.
func relResync(
	r *rand.Rand, log replay.Log,
) (metaVariant, bool, error) {
	out := append([]replay.Entry(nil), log.Entries...)
	changed := false
	var last time.Time
	if n := len(log.Entries); n > 0 {
		last = log.Entries[n-1].At
	}
	for i, entry := range log.Entries {
		k := entry.Observation.Kind
		if k != inventory.Observed && k != inventory.Related {
			continue
		}
		if r.IntN(3) != 0 {
			continue
		}
		at := entry.At.Add(time.Duration(1+r.IntN(60)) * time.Second)
		if at.After(last) || reportedBefore(log.Entries[i+1:], entry, at) {
			continue
		}
		again := entry
		again.At, again.Observation.At = at, at
		out, changed = append(out, again), true
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].At.Before(out[j].At)
	})
	v := metaVariant{log: replay.Log{Start: log.Start, Entries: out},
		back: metaIdentity}
	return v, changed, nil
}

// reportedBefore reports whether rest holds an observation about the
// entity of entry, or naming it, no later than at.
func reportedBefore(
	rest []replay.Entry, entry replay.Entry, at time.Time,
) bool {
	id := entry.Observation.Entity
	for _, next := range rest {
		if next.At.After(at) {
			return false
		}
		if next.Observation.Entity == id {
			return true
		}
		for _, target := range next.Observation.Targets {
			if target == id {
				return true
			}
		}
	}
	return false
}
