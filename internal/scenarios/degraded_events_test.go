package scenarios

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// Event transforms: what the Kubernetes event recorder and the API
// server do to events before kwatch can read them.

// Recorder constants (client-go tools/record).
const (
	// combinedPrefix starts the message of an aggregate event.
	combinedPrefix = "(combined from similar events): "
	// aggregateMessages distinct messages inside aggregateWindow for one
	// series make the recorder emit an aggregate instead.
	aggregateMessages = 10
	aggregateWindow   = 600 * time.Second
	// spamBurst events per object, then one per spamRefill.
	spamBurst  = 25
	spamRefill = 5 * time.Minute
	// stressBurst is an object that spent most of its burst on noise.
	stressBurst = 3
	// seriesFlush is how often events.k8s.io flushes the count of a
	// series after its second event.
	seriesFlush = 30 * time.Minute
)

// expiryDegradations are what the one-hour TTL takes: every event
// older than the TTL when kwatch starts again. Expiry at a relist is
// the late start of degraded_relist_test.go. Dropping the first event
// of a series, or the events never repeated, is not modelled: live, the
// API server expires events by age and a series keeps its newest
// report, so neither loss happens on its own.
func expiryDegradations(in degradeInput) []degradation {
	at := firstFailure(in.log).Add(65 * time.Minute)
	in.log.Entries = append(in.log.Entries[:len(in.log.Entries):len(
		in.log.Entries)], stillReported(in.log.Entries, at)...)
	return lateStart(in, "expiry", "relist after the TTL", at)
}

// retriedReasons are the events of a step that is tried again until it
// works, at most retryEvery apart: the volume provisioner, the kubelet's
// sandbox and mounts, a controller's creates.
var retriedReasons = map[string]bool{
	"ProvisioningFailed": true, "FailedCreatePodSandBox": true,
	"FailedMount": true, "FailedAttachVolume": true, "FailedCreate": true,
	// The kubelet's pull, and its create of a container.
	"Failed": true,
}

// retryEvery is the longest back-off between two tries, and so how fresh
// the newest report is of a failure that goes on.
const retryEvery = 5 * time.Minute

// stillReported are the events a cluster keeps writing after the log
// ends: the newest report of each series that was still being repeated
// when anything last happened, dated within retryEvery of at. A series
// that had stopped by then, and one whose object is gone, stays old.
func stillReported(entries []replay.Entry, at time.Time) []replay.Entry {
	if len(entries) == 0 {
		return nil
	}
	s := newRelistState()
	newest := map[seriesKey]int{}
	for i, en := range entries {
		s.fold(i, en.Observation)
		if isNote(en) && retriedReasons[en.Observation.Note.Reason] {
			newest[seriesOf(en.Observation)] = i
		}
	}
	end := entries[len(entries)-1].At
	seen := at.Add(-retryEvery / 2)
	var out []replay.Entry
	for i, en := range entries {
		o := en.Observation
		if j, ok := newest[seriesOf(o)]; !ok || i != j || !isNote(en) ||
			o.Note.Count < 2 || end.Sub(en.At) > retryEvery ||
			s.removedAfter(o.Entity, i) || !end.Before(seen) {
			continue
		}
		o.At, o.Note.At = seen, seen
		out = append(out, replay.Entry{At: seen, Observation: o})
	}
	return out
}

// filterNotes drops the note entries for which drop is true.
func filterNotes(
	entries []replay.Entry, drop func(replay.Entry) bool,
) edit {
	out := make([]replay.Entry, 0, len(entries))
	changed := 0
	for _, en := range entries {
		if isNote(en) && drop(en) {
			changed++
			continue
		}
		out = append(out, en)
	}
	return edit{entries: out, changed: changed}
}

// aggregationDegradations replace messages as the recorder does once a
// series carries too many distinct messages: as it does (ten inside ten
// minutes), and as an object that was already past that point when the
// scenario began.
func aggregationDegradations(in degradeInput) []degradation {
	var out []degradation
	out = append(out, in.variant("aggregation", "after ten messages",
		aggregate(in.log.Entries, false))...)
	return append(out, in.variant("aggregation", "already combined",
		aggregate(in.log.Entries, true))...)
}

// seenMessage is one distinct message of a series and when it came.
type seenMessage struct {
	at  time.Time
	msg string
}

// aggregate rewrites messages to the recorder's aggregate form. With
// saturated every message is one, as when the window was already full.
func aggregate(entries []replay.Entry, saturated bool) edit {
	window := map[seriesKey][]seenMessage{}
	out := make([]replay.Entry, len(entries))
	changed := 0
	for i, en := range entries {
		out[i] = en
		if !isNote(en) || strings.HasPrefix(en.Observation.Note.Message,
			combinedPrefix) {
			continue
		}
		key := seriesOf(en.Observation)
		window[key] = recordMessage(window[key], en)
		if saturated || len(window[key]) >= aggregateMessages {
			out[i].Observation.Note.Message = combinedPrefix +
				en.Observation.Note.Message
			changed++
		}
	}
	return edit{entries: out, changed: changed}
}

// recordMessage adds the message of en to a series window and drops the
// messages older than aggregateWindow.
func recordMessage(
	window []seenMessage, en replay.Entry,
) []seenMessage {
	msg := en.Observation.Note.Message
	kept := window[:0:0]
	found := false
	for _, s := range window {
		if en.At.Sub(s.at) > aggregateWindow {
			continue
		}
		if s.msg == msg {
			s.at, found = en.At, true
		}
		kept = append(kept, s)
	}
	if !found {
		kept = append(kept, seenMessage{at: en.At, msg: msg})
	}
	return kept
}

// spamDegradations are the events the recorder never sends or never
// refreshes: the spam filter per object, as it is and as it is for an
// object that already spent most of its burst, and the delayed counts
// of an events.k8s.io series.
func spamDegradations(in degradeInput) []degradation {
	var out []degradation
	out = append(out, in.variant("spam-filter", "burst 25",
		spamFilter(in.log.Entries, spamBurst))...)
	out = append(out, in.variant("spam-filter", "burst 3",
		spamFilter(in.log.Entries, stressBurst))...)
	return append(out, in.variant("spam-filter", "series flush",
		seriesFlushLag(in.log.Entries))...)
}

// spamKey is what the spam filter budgets: one reporter and object.
type spamKey struct {
	source  string
	entity  string
	warning bool
}

type bucket struct {
	tokens float64
	at     time.Time
}

// spamFilter keeps burst events per object and reporter, then one per
// spamRefill. Every report counts, as the filter runs on each send.
func spamFilter(entries []replay.Entry, burst int) edit {
	buckets := map[spamKey]*bucket{}
	return filterNotes(entries, func(en replay.Entry) bool {
		o := en.Observation
		key := spamKey{o.Note.Source, o.Entity.String(), o.Note.Warning}
		b := buckets[key]
		if b == nil {
			b = &bucket{tokens: float64(burst), at: en.At}
			buckets[key] = b
		}
		b.tokens = min(float64(burst), b.tokens+
			float64(en.At.Sub(b.at))/float64(spamRefill))
		b.at = en.At
		if b.tokens < 1 {
			return true
		}
		b.tokens--
		return false
	})
}

// seriesFlushLag keeps the first two reports of a series, then one
// per seriesFlush: later counts stay in the reporter's memory.
func seriesFlushLag(entries []replay.Entry) edit {
	reports := map[seriesKey]int{}
	flushed := map[seriesKey]time.Time{}
	return filterNotes(entries, func(en replay.Entry) bool {
		key := seriesOf(en.Observation)
		reports[key]++
		if reports[key] <= 2 {
			flushed[key] = en.At
			return false
		}
		if en.At.Sub(flushed[key]) < seriesFlush {
			return true
		}
		flushed[key] = en.At
		return false
	})
}
