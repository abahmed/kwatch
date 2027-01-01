package kube

import (
	"math"
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// maxUsageRecords bounds the usage history kept across a restart. A
// record of a full day is 2.7 KiB at most (TestUsageRecordSize), so
// the stored history stays under about 105 MiB, and the bound holds
// every container of a cluster of 25,000 pods. Past it, the containers
// an open incident is about go first, then those that restarted (an
// ended run is what an OOM explanation reads), then the most recently
// read (worthiest).
const maxUsageRecords = 40000

// The worth tiers of a container's usage history, the highest kept
// first.
const (
	usageSteady = iota
	usageRestarted
	usageOpen
)

// UsageRecord is the stored memory and CPU history of one container.
// It is part of the state file: fields may be added, never renamed, and
// a record that misses one restores the rest.
type UsageRecord struct {
	// Node is where the container was last read, Seen when.
	Node string    `json:"node,omitempty"`
	Seen time.Time `json:"seen"`
	// UID is the UID of the pod the container ran in. Records saved
	// before it was stored have none.
	UID string `json:"uid,omitempty"`
	// Started is the start time of the container's current run.
	Started time.Time `json:"started,omitzero"`
	// Run and Prev are the current and previous runs' memory use,
	// Earlier the run before Prev.
	Run     *UsageRun `json:"run,omitempty"`
	Prev    *UsageRun `json:"prev,omitempty"`
	Earlier *UsageRun `json:"earlier,omitempty"`
	// Hours are the hourly peaks of the last 24 hours, oldest first.
	Hours []UsageHour `json:"hours,omitempty"`
	// Ends are the peaks of the last ended runs, oldest first.
	Ends []UsageEnd `json:"ends,omitempty"`
}

// UsageRun is the memory use of one run of a container (memoryRun).
type UsageRun struct {
	Samples  int       `json:"samples"`
	FirstAt  time.Time `json:"firstAt"`
	LastAt   time.Time `json:"lastAt"`
	BeforeAt time.Time `json:"beforeAt,omitzero"`
	First    float64   `json:"first"`
	Peak     float64   `json:"peak"`
	Last     float64   `json:"last"`
	Before   float64   `json:"before,omitempty"`
	Drawdown float64   `json:"drawdown,omitempty"`
}

// UsageHour is the highest working set and CPU use of one clock hour.
type UsageHour struct {
	// Start is the start of the hour, in UTC.
	Start       time.Time `json:"start"`
	MemoryBytes float64   `json:"memoryBytes,omitempty"`
	CPUMilli    float64   `json:"cpuMilli,omitempty"`
}

// UsageHours returns the hourly memory and CPU peaks of a container over
// the last 24 hours, oldest first; nil when it has no history. The
// dashboard reads it to draw a container's day.
func (p *StatsPoller) UsageHours(id inventory.EntityID) []UsageHour {
	now := p.cfg.Now()
	p.memory.mu.Lock()
	defer p.memory.mu.Unlock()
	history := p.memory.containers[id]
	if history == nil {
		return nil
	}
	return history.usageHours(now)
}

// usageHours lists the slots inside the window, oldest first.
func (h *memoryHistory) usageHours(now time.Time) []UsageHour {
	oldest := now.Unix()/3600 - memoryWindowHours
	var out []UsageHour
	for _, slot := range h.hours {
		if slot.hour > oldest && slot.hour != 0 {
			out = append(out, UsageHour{
				Start:       time.Unix(slot.hour*3600, 0).UTC(),
				MemoryBytes: slot.bytes, CPUMilli: slot.milli,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Start.Before(out[j].Start)
	})
	return out
}

// snapshot is the history to store: every container read within the
// window, at most maxUsageRecords of them (worthiest).
func (l *memoryLog) snapshot(now time.Time) map[inventory.EntityID]UsageRecord {
	return l.snapshotKeeping(now, nil)
}

// snapshotKeeping is snapshot where open, when set, reports the
// containers an open incident is about.
func (l *memoryLog) snapshotKeeping(
	now time.Time, open func(inventory.EntityID) bool,
) map[inventory.EntityID]UsageRecord {
	cutoff := now.Add(-memoryWindowHours * time.Hour)
	l.mu.Lock()
	defer l.mu.Unlock()
	ids := make([]inventory.EntityID, 0, len(l.containers))
	for id, history := range l.containers {
		if !history.seen.Before(cutoff) {
			ids = append(ids, id)
		}
	}
	ids = worthiest(ids, maxUsageRecords, func(id inventory.EntityID) int {
		switch {
		case open != nil && open(id):
			return usageOpen
		case l.containers[id].restarted():
			return usageRestarted
		}
		return usageSteady
	}, func(id inventory.EntityID) time.Time {
		return l.containers[id].seen
	})
	out := make(map[inventory.EntityID]UsageRecord, len(ids))
	for _, id := range ids {
		out[id] = l.containers[id].stableRecord(now)
	}
	return out
}

// restore adds stored histories of containers the log does not hold
// yet. Records outside the window or with no reading are skipped, and
// at most maxUsageRecords are kept (worthiest).
func (l *memoryLog) restore(
	records map[inventory.EntityID]UsageRecord, now time.Time,
) int {
	cutoff := now.Add(-memoryWindowHours * time.Hour)
	ids := make([]inventory.EntityID, 0, len(records))
	for id, r := range records {
		if !id.IsZero() && !r.Seen.Before(cutoff) && !r.Seen.After(now) {
			ids = append(ids, id)
		}
	}
	ids = worthiest(ids, maxUsageRecords, func(id inventory.EntityID) int {
		if r := records[id]; r.Prev != nil || len(r.Ends) > 0 {
			return usageRestarted
		}
		return usageSteady
	}, func(id inventory.EntityID) time.Time {
		return records[id].Seen
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	restored := 0
	for _, id := range ids {
		if l.containers[id] == nil {
			l.containers[id] = historyOf(records[id], now)
			restored++
		}
	}
	return restored
}

// worthiest keeps at most limit of ids: the highest worth first, then
// the most recently seen, then in key order. Every container read in a
// round shares the round's time, so the worth decides who is kept, not
// the names. Within the limit ids are returned as they are.
func worthiest(
	ids []inventory.EntityID, limit int,
	worth func(inventory.EntityID) int,
	seen func(inventory.EntityID) time.Time,
) []inventory.EntityID {
	if len(ids) <= limit {
		return ids
	}
	type ranked struct {
		id    inventory.EntityID
		worth int
		seen  time.Time
		key   string
	}
	list := make([]ranked, len(ids))
	for i, id := range ids {
		list[i] = ranked{id: id, worth: worth(id), seen: seen(id),
			key: id.String()}
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		switch {
		case a.worth != b.worth:
			return a.worth > b.worth
		case !a.seen.Equal(b.seen):
			return a.seen.After(b.seen)
		}
		return a.key < b.key
	})
	out := make([]inventory.EntityID, limit)
	for i := range out {
		out[i] = list[i].id
	}
	return out
}

// restarted reports a container kwatch saw end a run.
func (h *memoryHistory) restarted() bool {
	return h.prev.samples > 0 || len(h.ends) > 0
}

// record is the history as stored.
func (h *memoryHistory) record(now time.Time) UsageRecord {
	// Seen and the last reading of a run are stored to the save
	// interval: they move every poll, and exact times would make the
	// store rewrite every record on every save.
	return UsageRecord{
		Node: h.node, Seen: h.seen.Truncate(usageSaveEvery),
		UID: h.uid, Started: h.started,
		Run: runRecord(h.run), Prev: runRecord(h.prev),
		Earlier: runRecord(h.earlier),
		Hours:   h.usageHours(now), Ends: endRecords(h.ends),
	}
}

func runRecord(r memoryRun) *UsageRun {
	if r.samples == 0 {
		return nil
	}
	return &UsageRun{
		Samples: r.samples, FirstAt: r.firstAt,
		LastAt:   r.lastAt.Truncate(usageSaveEvery),
		BeforeAt: r.beforeAt, First: r.first, Peak: r.peak,
		Last: r.last, Before: r.before, Drawdown: r.drawdown,
	}
}

// historyOf rebuilds a history from its record. Hours outside the
// window and readings that are not a usable number are dropped.
func historyOf(r UsageRecord, now time.Time) *memoryHistory {
	h := &memoryHistory{
		node: r.Node, seen: r.Seen, uid: r.UID, started: r.Started,
		run: runOf(r.Run), prev: runOf(r.Prev), earlier: runOf(r.Earlier),
		ends: endsOf(r.Ends),
	}
	oldest := now.Unix()/3600 - memoryWindowHours
	newest := now.Unix() / 3600
	for _, hour := range r.Hours {
		at := hour.Start.Unix() / 3600
		if at <= oldest || at > newest {
			continue
		}
		slot := h.slot(hour.Start)
		slot.bytes = max(slot.bytes, usable(hour.MemoryBytes))
		slot.milli = max(slot.milli, usable(hour.CPUMilli))
	}
	return h
}

func runOf(r *UsageRun) memoryRun {
	if r == nil || r.Samples <= 0 {
		return memoryRun{}
	}
	return memoryRun{
		samples: r.Samples, firstAt: r.FirstAt, lastAt: r.LastAt,
		beforeAt: r.BeforeAt, first: usable(r.First),
		peak: usable(r.Peak), last: usable(r.Last),
		before: usable(r.Before), drawdown: usable(r.Drawdown),
	}
}

// usable maps a negative or non-finite stored number to zero.
func usable(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}
