package alertmanager

import (
	"sync"
	"time"
)

// maxRecords bounds the alert records; the least recently seen go first.
const maxRecords = 5000

// recordTTL is how long a record outlives its last sighting. A resolved
// alert that arrives after that is ignored as unknown.
const recordTTL = 48 * time.Hour

// record is what kwatch keeps per groupKey and fingerprint.
type record struct {
	status   string
	startsAt time.Time
	lastSeen time.Time
	matched  bool
}

// store is the dedup table. A repeat with the same status only
// refreshes lastSeen.
type store struct {
	mu      sync.Mutex
	records map[string]*record
}

func newStore() *store { return &store{records: map[string]*record{}} }

// observe notes a sighting. fresh is true when the alert is new or its
// status changed; known is true when a record existed before.
func (s *store) observe(
	key, status string, startsAt, now time.Time, matched bool,
) (fresh, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.prune(now)
	r, ok := s.records[key]
	if ok && now.Sub(r.lastSeen) >= recordTTL {
		ok = false
	}
	if !ok {
		s.records[key] = &record{status: status, startsAt: startsAt,
			lastSeen: now, matched: matched}
		return true, false
	}
	r.lastSeen = now
	became := matched && !r.matched
	r.matched = matched
	if r.status == status {
		// Unmatched before and matched now (the inventory caught up):
		// deliver it once.
		return became, true
	}
	r.status = status
	return true, true
}

// forget drops a record, so the alert's next sighting is new.
func (s *store) forget(key string) {
	s.mu.Lock()
	delete(s.records, key)
	s.mu.Unlock()
}

// has reports a live record for key.
func (s *store) has(key string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.records[key]
	return ok && now.Sub(r.lastSeen) < recordTTL
}

func (s *store) prune(now time.Time) {
	if len(s.records) < maxRecords {
		return
	}
	var oldestKey string
	var oldest time.Time
	for k, r := range s.records {
		if now.Sub(r.lastSeen) >= recordTTL {
			delete(s.records, k)
			continue
		}
		if oldestKey == "" || r.lastSeen.Before(oldest) {
			oldestKey, oldest = k, r.lastSeen
		}
	}
	if len(s.records) >= maxRecords {
		delete(s.records, oldestKey)
	}
}
