package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxWarningReports bounds the reports whose counts the sampler keeps
// per entity: a Node or a Deployment lives for months while its Event
// objects come and go.
const maxWarningReports = 32

// warningCount is the count a report had when last seen.
type warningCount struct {
	count int
	at    time.Time
}

// warningCounts are the counts of one entity's reports, by warningKey.
type warningCounts map[string]warningCount

// see records count for key at at and returns the count seen before,
// if any. Past maxWarningReports the report seen longest ago is
// forgotten: if it comes back, it counts as a first sighting.
func (w warningCounts) see(
	key string, count int, at time.Time,
) (int, bool) {
	previous, known := w[key]
	if !known && len(w) >= maxWarningReports {
		oldest := ""
		for k, seen := range w {
			if oldest == "" || seen.at.Before(w[oldest].at) {
				oldest = k
			}
		}
		delete(w, oldest)
	}
	w[key] = warningCount{count, at}
	return previous.count, known
}

// sampleWarning counts Warning events per hour for the workload the
// event is about. Each report adds only the occurrences it adds to the
// count already seen; the first sighting of a report adds the one it
// stands for, since when its earlier occurrences happened is not known.
func (b *baselineSampler) sampleWarning(o inventory.Observation) {
	note := o.Note
	if !note.Warning || note.Reason == "" {
		return
	}
	seen := b.warnings[o.Entity]
	if seen == nil {
		seen = make(warningCounts)
		b.warnings[o.Entity] = seen
	}
	total := max(note.Count, 1)
	previous, known := seen.see(warningKey(note), total, o.At)
	added := 1
	if known {
		added = total - previous
	}
	if known && note.Origin == "" {
		// Without an origin a count that did not rise is a new event.
		added = max(added, 1)
	}
	workload, ok := b.warningWorkload(o.Entity)
	if ok && added > 0 {
		// Readiness and liveness failures are learned apart: each is
		// judged against its own usual.
		b.model.Baselines().AddWarning(workload,
			inventory.WarningTopic(note.Reason, note.Topic), added, o.At)
	}
	b.sweepWarnings()
}

// warningKey names the report a Warning note came from: its Event
// object, else its reason and topic. One reason may have several
// Events, such as a container's readiness and liveness failures, each
// counting on its own.
func warningKey(note inventory.Note) string {
	if note.Origin != "" {
		return note.Origin
	}
	return note.Reason + "/" + note.Topic
}

// warningWorkload is the workload a Warning about id counts for. The
// kubelet files probe and back-off events on the container, which is
// part of its pod: the workload is the pod's. A container whose pod is
// not known yet counts for none, so no container keeps a baseline.
func (b *baselineSampler) warningWorkload(
	id inventory.EntityID,
) (inventory.EntityID, bool) {
	if id.Kind == kube.KindContainer {
		pods := b.model.Related(id, inventory.PartOf, inventory.Outgoing)
		if len(pods) == 0 {
			return inventory.EntityID{}, false
		}
		id = pods[0]
	}
	return b.workload(id), true
}

// warningSweepFloor is how many entities' warning counters the sampler
// holds before it looks for counters of entities that are gone.
const warningSweepFloor = 4096

// sweepWarnings drops the counters of entities that are not in the
// model. A late Warning event about a deleted pod (events outlive pods
// by an hour) creates a counter after the pod's Gone was seen, so
// nothing else would ever remove it. The sweep runs when the map has
// doubled since the last one, so its cost is amortized.
func (b *baselineSampler) sweepWarnings() {
	if len(b.warnings) < max(b.sweepAt, warningSweepFloor) {
		return
	}
	for id := range b.warnings {
		if !b.model.Exists(id) {
			delete(b.warnings, id)
		}
	}
	b.sweepAt = 2 * len(b.warnings)
}
