package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
)

// tickStep is how often the ack tests advance the lifecycle.
const tickStep = 10 * time.Second

// An ack annotation left on the node by an incident a day ago is stale
// for today's incident. A restart while today's incident still settles
// keeps it stale: the announcement does not say "acknowledged" with
// yesterday's note, and the page is reminded of after six hours.
func TestStaleAckStaysStaleAfterARestartWhileSettling(t *testing.T) {
	for _, restart := range []bool{false, true} {
		r := newRig(t, Config{})
		annotateAck("yesterday: replacing disk")(r, at(-24*time.Hour))
		r.raise(at(0), nodeDown())
		r.tick(at(5 * time.Second))
		if restart {
			recs := r.m.Export()
			require.Equal(t, Settling, recs[0].State)
			next := newRig(t, Config{})
			// kwatch lists the node again at its start, 10s later.
			annotateAck("yesterday: replacing disk")(next, at(10*time.Second))
			next.m.Restore(recs, at(10*time.Second+5*time.Minute))
			next.m.SettleGrace(at(40 * time.Second))
			next.raise(at(12*time.Second), nodeDown())
			r = next
		}
		reminded := false
		for now := 15 * time.Second; now < 8*time.Hour; now += tickStep {
			for _, d := range r.tick(at(now)) {
				if d.Action == Announce && d.Incident.Ack != nil {
					t.Errorf("restart=%v: announced as acknowledged by "+
						"a stale annotation", restart)
				}
				reminded = reminded || d.Reason == ReasonReminder
			}
		}
		if !reminded {
			t.Errorf("restart=%v: the page was never reminded of in 8h",
				restart)
		}
	}
}

// A stale ack (set before the incident) is ignored, with or without a
// restart.
func TestRestoreParityStaleAck(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		return []parityOp{
			{0, "tick", nil, annotateAck("old")},
			{time.Hour, "raise", []detection.Finding{n}, nil},
			{time.Hour + 5*time.Second, "tick", nil, nil},
			{time.Hour + 2*time.Minute, "tick", nil, nil},
			{time.Hour + 30*time.Minute, "tick", nil, nil},
			{3 * time.Hour, "tick", nil, nil},
		}
	}
	for _, g := range []time.Duration{0, 2 * time.Minute} {
		n := parityCompare(t, "stale-ack", setup, 10*time.Second,
			9*time.Hour, g)
		if n > 0 {
			t.Errorf("grace %v: %d divergences", g, n)
		}
	}
}

// A fresh ack set while the incident runs is told once and stops the
// page reminder, with or without a restart.
func TestRestoreParityFreshAck(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		return []parityOp{
			{0, "raise", []detection.Finding{n}, nil},
			{2 * time.Minute, "tick", nil, annotateAck("on it")},
			{5 * time.Minute, "tick", nil, nil},
			{time.Hour, "tick", nil, nil},
			{5 * time.Hour, "tick", nil, nil},
		}
	}
	for _, g := range []time.Duration{0, 2 * time.Minute} {
		n := parityCompare(t, "fresh-ack", setup, 10*time.Second,
			9*time.Hour, g)
		if n > 0 {
			t.Errorf("grace %v: %d divergences", g, n)
		}
	}
}

// An ack set while the incident settles is adopted at announce, with or
// without a restart.
func TestRestoreParityAckAtAnnounce(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		n.Severity = detection.Warning
		return []parityOp{
			{0, "raise", []detection.Finding{n}, nil},
			{5 * time.Second, "tick", nil, annotateAck("on it")},
			{10 * time.Second, "tick", nil, nil},
			{3 * time.Minute, "tick", nil, nil},
			{time.Hour, "tick", nil, nil},
		}
	}
	for _, g := range []time.Duration{0, 2 * time.Minute} {
		n := parityCompare(t, "ack-announce", setup, 5*time.Second,
			9*time.Hour, g)
		if n > 0 {
			t.Errorf("grace %v: %d divergences", g, n)
		}
	}
}

// The ack of an earlier incident of the same node, left behind, does
// not acknowledge a new incident opened after the old one is forgotten.
func TestRestoreParityAckLeftFromEarlierIncident(t *testing.T) {
	setup := func(t *testing.T, r *rig) []parityOp {
		n := nodeDown()
		return []parityOp{
			{0, "raise", []detection.Finding{n}, nil},
			{2 * time.Minute, "tick", nil, annotateAck("on it")},
			{5 * time.Minute, "clear", []detection.Finding{n}, nil},
			{20 * time.Minute, "tick", nil, nil},
			{5 * time.Hour, "raise", []detection.Finding{n}, nil},
			{5*time.Hour + 10*time.Second, "tick", nil, nil},
			{5*time.Hour + 5*time.Minute, "tick", nil, nil},
		}
	}
	for _, g := range []time.Duration{0, 2 * time.Minute} {
		n := parityCompare(t, "ack-left", setup, 10*time.Second,
			13*time.Hour, g)
		if n > 0 {
			t.Errorf("grace %v: %d divergences", g, n)
		}
	}
}
