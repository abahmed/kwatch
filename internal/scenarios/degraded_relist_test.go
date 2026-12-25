package scenarios

import (
	"fmt"
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// Transforms of when kwatch sees what: a start after the failure began,
// and a watch that dropped. Both end in a relist, which delivers the
// latest state of each object and none of the transitions between.

// minLateSpan is the least time between the first failure and the end
// of a log for the late starts inside it to mean anything.
const minLateSpan = time.Minute

// informerSource is the source of the kinds an informer lists; probes,
// log readers and metrics have no relist and simply miss the window.
const informerSource = "kubernetes"

// crashLogSource is the source of the last lines of a crashed run. They
// are not watched: kwatch asks for them whenever the model shows a run
// it has not read, so what it missed in a gap it reads right after.
const crashLogSource = "crash-log"

// lateStartDegradations are kwatch installed for the first time (or
// restarted with its state lost) one minute and then a quarter, a half
// and three quarters of the way after the first failure. Each start
// finds the objects as they are, the events the API still holds, and
// no history. A restart that keeps its state file is the restore
// parity tests, not this.
func lateStartDegradations(in degradeInput) []degradation {
	first := firstFailure(in.log)
	span := lastAt(in.log).Sub(first)
	var out []degradation
	out = append(out, lateStart(in, "late-start", "first install, 1m after",
		first.Add(minLateSpan))...)
	if span < minLateSpan {
		return out
	}
	for _, frac := range []float64{0.25, 0.5, 0.75} {
		jitter := frac + (in.rng.Float64()-0.5)/10
		at := first.Add(time.Duration(float64(span) * jitter))
		label := fmt.Sprintf("first install, %.0f%% of the way",
			jitter*100)
		out = append(out, lateStart(in, "late-start", label, at)...)
	}
	return out
}

// lateStart is a degradation whose kwatch starts at at: the entries
// before it become one relist, and the sync is signalled then.
func lateStart(
	in degradeInput, family, label string, at time.Time,
) []degradation {
	if in.e.SyncAfter > 0 {
		at = laterOf(at, in.log.Start.Add(time.Duration(in.e.SyncAfter)))
	}
	i := sort.Search(len(in.log.Entries), func(i int) bool {
		return in.log.Entries[i].At.After(at)
	})
	if i == 0 {
		return nil
	}
	entries := restoreRelist(in.log.Entries[:i], at)
	entries = append(entries, dateEdits(in.log.Entries[:i], at)...)
	entries = append(entries, in.log.Entries[i:]...)
	out := in.variant(family, label, edit{entries: entries, changed: i})
	for j := range out {
		// kwatch begins at at: its clock starts there, so the findings
		// of the first list read as seen at start, as they do live.
		out[j].log.Start = at
		out[j].opts.SyncAt = at
	}
	return out
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// watchGapDegradations drop every observation of a five to ten minute
// window, then relist (the engine is told the watch was stale until
// then, replay.StaleWindow): at the onset of the failure, in the middle of
// the scenario and near its end.
func watchGapDegradations(in degradeInput) []degradation {
	first := firstFailure(in.log)
	span := lastAt(in.log).Sub(first)
	var out []degradation
	for _, frac := range []float64{0, 0.4, 0.8} {
		length := 5*time.Minute + time.Duration(in.rng.Intn(301))*time.Second
		from := first.Add(time.Duration(float64(span) * frac))
		label := fmt.Sprintf("%s for %s", from.Format("15:04:05"), length)
		to := from.Add(length)
		out = append(out, in.staleVariant(watchGapFamily, label,
			gapEntries(in.log.Entries, from, to),
			&replay.StaleWindow{From: from, To: to,
				Kinds: informerKinds(in.log.Entries)})...)
	}
	return out
}

// gapEntries drops the entries in [from, to) and delivers the final
// state of the informer kinds at to. Metric evidence and kwatch's own
// probes do not come through a watch, so they arrive in the gap as they
// did.
func gapEntries(entries []replay.Entry, from, to time.Time) edit {
	var before, window, after, metrics []replay.Entry
	seen := map[inventory.EntityID]bool{}
	for _, en := range entries {
		switch {
		case en.At.Before(from):
			before = append(before, en)
			seen[en.Observation.Entity] = true
		case en.At.Before(to) && notWatched(en.Observation.Source):
			metrics = append(metrics, en)
		case en.At.Before(to):
			window = append(window, en)
		default:
			after = append(after, en)
		}
	}
	out := append(append(before, metrics...), gapRelist(window, seen, to)...)
	return edit{entries: append(out, after...), changed: len(window)}
}

// gapRelist is what the informers list when the watch is back: the
// latest state of every object they changed during the gap, and the
// removal of every object known before it that went away. Objects
// that came and went inside the gap are never heard of, and the kinds
// that are not informers have no relist. An informer compares each
// listed object with the one it cached before the gap, so what changed
// in between is still told, once, when the watch is back (gapChanges).
func gapRelist(
	window []replay.Entry, seen map[inventory.EntityID]bool, at time.Time,
) []replay.Entry {
	var informed []replay.Entry
	for _, en := range window {
		if en.Observation.Source == informerSource ||
			en.Observation.Source == crashLogSource {
			informed = append(informed, en)
		}
	}
	s := newRelistState()
	for i, en := range informed {
		s.fold(i, en.Observation)
	}
	picked := s.picked(informed, at)
	live := map[inventory.EntityID]int{}
	for key, i := range s.latest {
		live[key.entity] = max(live[key.entity], i+1)
	}
	for id, i := range s.gone {
		if seen[id] && live[id] <= i {
			picked = append(picked, i)
		}
	}
	sort.Ints(picked)
	out := make([]replay.Entry, 0, len(picked))
	for _, i := range picked {
		obs := informed[i].Observation
		obs.At = at
		out = append(out, replay.Entry{At: at, Observation: obs})
	}
	return append(out, gapChanges(informed, s, at)...)
}

// informerKinds are the kinds an informer lists in entries, sorted.
// Kinds only derived or probed (registries, zones, probes) have no
// watch to go stale, so the engine still sees them as fresh in a gap.
func informerKinds(entries []replay.Entry) []inventory.Kind {
	seen := map[inventory.Kind]bool{}
	var kinds []inventory.Kind
	for _, en := range entries {
		o := en.Observation
		if o.Source != informerSource || seen[o.Entity.Kind] {
			continue
		}
		seen[o.Entity.Kind] = true
		kinds = append(kinds, o.Entity.Kind)
	}
	sort.Slice(kinds, func(i, j int) bool { return kinds[i] < kinds[j] })
	return kinds
}

// notWatched reports a source whose evidence does not come through a
// watch: metrics and kwatch's own probes.
func notWatched(source string) bool {
	return source == kube.MetricsSource || source == kube.ProbeSource
}
