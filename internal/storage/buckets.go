package storage

import "time"

// Bucket names one data class in the state file. Each class has one
// shape: keyed (the latest value per key) or log (time-ordered entries
// per entity). Use the typed constructors below rather than a Bucket
// directly; they pick the right shape for you.
type Bucket string

// Data classes. The comment says what the key is and how long data stays.
const (
	// Incidents: key incident ID, value the incident record. A resolved
	// record expires when its writer says so (resolve time plus 7 days).
	Incidents Bucket = "incidents"
	// Changes: one log stream of full change records for workloads,
	// config and policy, 7 days and at most DefaultChangesCap bytes.
	Changes Bucket = "changes"
	// Baselines: key workload or entity, rolling aggregates. No expiry
	// here: the pipeline's history writer deletes the baseline of a
	// workload that is gone and got no sample for inventory.BaselineTTL
	// (7 days), which it knows and the store does not. A write time
	// would not do: a quiet, live workload is not rewritten for weeks.
	Baselines Bucket = "baselines"
	// Evidence: a log per incident ID, 30 days and at most
	// DefaultEvidenceCap bytes. Nothing writes it in this version, so it
	// stays empty: the excerpts an incident quotes live in its record.
	// It is kept so the file layout, its retention and its cap stay
	// valid, and entries an older file holds still expire.
	Evidence Bucket = "evidence"
	// Timeline: log per entity (health transitions, changes, events and
	// decisions), 7 days and at most DefaultTimelineCap bytes.
	Timeline Bucket = "timeline"
	// Fingerprints: key object, value its last seen digest. No expiry
	// here: the pipeline saves the digests of the objects it watches as
	// a complete snapshot (storage.Mirror), so an object that is gone
	// is deleted by the next save, within 5 minutes.
	Fingerprints Bucket = "fingerprints"
	// State: small lifecycle values (cluster identity, version, session,
	// upgrade bookkeeping), no expiry.
	State Bucket = "state"
	// Threads: provider thread IDs, no expiry.
	Threads Bucket = "threads"
	// Outbox: key delivery sequence, value one queued delivery job. The
	// delivery manager bounds it (entry count and age) and removes a job
	// once a provider accepted it, so it has no expiry here.
	Outbox Bucket = "outbox"
	// Flight: one log stream of sanitized observation batches, the
	// flight recorder (internal/flight). 48 hours and at most
	// DefaultFlightCap bytes, oldest first.
	Flight Bucket = "flight"
	// Trails: key incident ID, value what became of that incident's
	// messages (the dashboard's "who was told"). Delivery bounds it to
	// the incidents it remembers; a trail whose incident is gone is
	// dropped at the next load. No expiry here. Older files without
	// this bucket get it on open, empty.
	Trails Bucket = "trails"
	// Usage: key container, value its memory and CPU history of the
	// last 24 hours. Its writer bounds the entry count and sets each
	// expiry (last reading plus 24 hours).
	Usage Bucket = "usage"
)

// shape is how a bucket lays out its keys.
type shape int

const (
	keyed shape = iota
	logged
)

// spec is the fixed description of one bucket.
type spec struct {
	name  Bucket
	shape shape
}

// specs lists every bucket; Open creates each one.
var specs = []spec{
	{Incidents, keyed}, {Changes, logged}, {Baselines, keyed},
	{Evidence, logged}, {Timeline, logged},
	{Fingerprints, keyed}, {State, keyed}, {Threads, keyed},
	{Outbox, keyed}, {Flight, logged}, {Trails, keyed},
	{Usage, keyed},
}

// Retention and size defaults. They are constants
// rather than configuration: no existing setting carries them, and the
// defaults fit the default 2Gi volume budget.
const (
	// DefaultLogRetention keeps entries of the evidence bucket, which
	// nothing writes now, for 30 days after the entry time.
	DefaultLogRetention = 30 * 24 * time.Hour
	// DefaultSizeCap is the total logical size (key and value bytes)
	// the compactor keeps the store under: 512 MiB, a quarter of the
	// default 2Gi volume. The file is larger than its logical size
	// (bbolt pages are rarely full and freed pages are not returned);
	// once it passes the cap by a quarter (640 MiB) the next Open or
	// Claim rewrites it. The rewrite copies the live data next to the
	// file, up to 512 MiB more plus a 64 MiB margin, so the peak of
	// about 1.2 GiB stays well under 2Gi.
	DefaultSizeCap int64 = 512 << 20
	// DefaultEvidenceCap bounds the evidence bucket to a quarter of the
	// total cap (128 MiB). Nothing writes it now, so the room is unused;
	// the caps' sum still counts it (TestHistoryCapsLeaveRoomUnderTheSizeCap).
	DefaultEvidenceCap = DefaultSizeCap / 4
	// DefaultTimelineRetention keeps timeline entries for 7 days. The
	// timeline is a write-only trail for post-mortems: what the
	// lifecycle remembers (resolved incidents, baselines, recurrence)
	// is stored in its own buckets and is at most 7 days old. A busy
	// cluster writes a timeline entry every second or two, so 30 days
	// of it filled the state file and made every start check it.
	DefaultTimelineRetention = 7 * 24 * time.Hour
	// DefaultChangeRetention keeps change records for 7 days. A restart
	// restores only the last day of them; the rest is for a post-mortem.
	DefaultChangeRetention = 7 * 24 * time.Hour
	// DefaultChangesCap bounds the change records to 32 MiB; the oldest
	// go first. A cluster of 15,000 pods writes about 1 MB of them an
	// hour (most of it deleted short-lived custom resources), so the
	// cap holds about 30 hours there: more than the day a restart
	// restores, less than the 7 days of DefaultChangeRetention.
	DefaultChangesCap int64 = 32 << 20
	// DefaultTimelineCap bounds the timeline to 32 MiB however fast a
	// cluster writes; the oldest go first. A small cluster keeps the 7
	// days of DefaultTimelineRetention. One of 15,000 pods writes about
	// 17 MB an hour, so it keeps only the last 2 hours or so.
	DefaultTimelineCap int64 = 32 << 20
	// DefaultFlightRetention keeps the flight recording for 48 hours.
	DefaultFlightRetention = 48 * time.Hour
	// DefaultFlightCap bounds the flight recording to 64 MiB. Past it
	// the oldest batches go first, so a busy cluster keeps fewer hours,
	// never more bytes: about 12 hours at 15,000 pods (5.6 MB an hour).
	DefaultFlightCap int64 = 64 << 20
)

// Policy is what the compactor enforces.
type Policy struct {
	// Retention is how long log entries stay, by bucket. A bucket that
	// is absent, keyed, or has zero retention keeps entries.
	Retention map[Bucket]time.Duration
	// EvidenceCap bounds the evidence bucket, oldest first.
	EvidenceCap int64
	// TimelineCap bounds the timeline bucket, oldest first.
	TimelineCap int64
	// ChangesCap bounds the changes bucket, oldest first.
	ChangesCap int64
	// FlightCap bounds the flight recording bucket, oldest first.
	FlightCap int64
	// SizeCap bounds the whole store. Only evictable data (history log
	// entries) is deleted, oldest first, and it always keeps at least a
	// quarter of the cap; pinned data over the cap is reported as
	// Stats.OverCap. A file larger than SizeCap lowers the target by
	// the excess (see physical.go). Zero means DefaultSizeCap.
	SizeCap int64
	// Batch is the most entries one transaction scans or deletes.
	// Zero means defaultBatch.
	Batch int
}

// DefaultPolicy returns the production retention and caps.
func DefaultPolicy() Policy {
	return Policy{
		Retention: map[Bucket]time.Duration{
			Changes: DefaultChangeRetention, Evidence: DefaultLogRetention,
			Timeline: DefaultTimelineRetention,
			Flight:   DefaultFlightRetention,
		},
		EvidenceCap: DefaultEvidenceCap,
		TimelineCap: DefaultTimelineCap,
		ChangesCap:  DefaultChangesCap,
		FlightCap:   DefaultFlightCap,
		SizeCap:     DefaultSizeCap,
		Batch:       defaultBatch,
	}
}

func capOrDefault(size int64) int64 {
	if size <= 0 {
		return DefaultSizeCap
	}
	return size
}

// IncidentRecords is the incidents bucket: one record per incident ID.
func IncidentRecords[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Incidents}
}

// BaselineValues is the baselines bucket: one aggregate per entity.
func BaselineValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Baselines}
}

// FingerprintValues is the fingerprints bucket: one digest per object.
func FingerprintValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Fingerprints}
}

// StateValues is the state bucket: small named lifecycle values.
func StateValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: State}
}

// ThreadValues is the threads bucket: provider thread IDs.
func ThreadValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Threads}
}

// OutboxValues is the outbox bucket: delivery jobs not yet accepted.
func OutboxValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Outbox}
}

// TrailValues is the trails bucket: delivery attempts per incident.
func TrailValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Trails}
}

// UsageValues is the usage bucket: container usage history.
func UsageValues[T any](s *Store) Keyed[T] {
	return Keyed[T]{store: s, bucket: Usage}
}

// ChangeLog is the changes bucket: what changed, per object key.
func ChangeLog[T any](s *Store) Log[T] {
	return Log[T]{store: s, bucket: Changes}
}

// EvidenceLog is the evidence bucket, per incident ID. Nothing writes
// it in this version (see Evidence).
func EvidenceLog[T any](s *Store) Log[T] {
	return Log[T]{store: s, bucket: Evidence}
}

// TimelineLog is the timeline bucket: what happened, per entity.
func TimelineLog[T any](s *Store) Log[T] {
	return Log[T]{store: s, bucket: Timeline}
}

// FlightLog is the flight recorder bucket: sanitized observation
// batches, under one stream name.
func FlightLog[T any](s *Store) Log[T] {
	return Log[T]{store: s, bucket: Flight}
}
