package alertmanager

import (
	"fmt"
	"testing"
	"time"
)

func TestObserveSeesAFiringWhoseEarlierEndWasLost(t *testing.T) {
	s := newStore()
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	seen := start.Add(time.Minute)
	s.observe("k", StatusFiring, start, seen, true)

	if fresh := s.observe("k", StatusFiring, start,
		seen.Add(time.Hour), true); fresh {
		t.Fatal("a repeat of the same firing must not be fresh")
	}
	again := seen.Add(2 * time.Hour)
	if fresh := s.observe("k", StatusFiring, again,
		again.Add(time.Minute), true); !fresh {
		t.Fatal("a start after the last sighting is another firing")
	}
	// Two Prometheus replicas can date one firing a little apart.
	if fresh := s.observe("k", StatusFiring, again.Add(15*time.Second),
		again.Add(time.Hour), true); fresh {
		t.Fatal("a slightly later start of a known firing is a repeat")
	}
}

func TestObserveOfAKnownAlertKeepsTheOthersWhenFull(t *testing.T) {
	s := newStore()
	at := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	for i := range maxRecords {
		s.observe(fmt.Sprint(i), StatusFiring, at,
			at.Add(time.Duration(i)*time.Millisecond), true)
	}
	later := at.Add(time.Hour)
	s.observe("9", StatusFiring, at, later, true)
	if !s.has("0", later) || len(s.records) != maxRecords {
		t.Fatal("a repeat must not push another alert out")
	}
	s.observe("new", StatusFiring, at, later, true)
	if s.has("0", later) || len(s.records) != maxRecords {
		t.Fatal("a new alert takes the place of the oldest one")
	}
}
