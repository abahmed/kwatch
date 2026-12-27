package dashboard

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// "Alerted" needs proof. The decision to announce an issue says nothing
// about whether a channel accepted the message: only a kept record of an
// accepted send or a saved thread reference does. An issue with neither
// is "confirmed": not counted as alerted, and not as "nobody was
// alerted" either.

// provenFunc reports whether a channel is known to have accepted a
// message of the occurrence of p from opened until closed (zero while
// it goes on). A nil provenFunc proves every told occurrence.
type provenFunc func(p incident.Incident, opened, closed time.Time) bool

// lateSend is how long after an occurrence closed its last message may
// still be accepted.
const lateSend = 10 * time.Minute

func (f provenFunc) of(p incident.Incident, opened, closed time.Time) bool {
	return f == nil || f(p, opened, closed)
}

// pick is the first of an optional proof.
func pickProof(proof []provenFunc) provenFunc {
	if len(proof) == 0 {
		return nil
	}
	return proof[0]
}

// proof reads the send trail and the saved thread references. A thread
// reference has no time, so it proves the current occurrence only.
func (s *Server) proof() provenFunc {
	var trail deliveryTrailSource
	if t := s.sources.trail.Load(); t != nil {
		trail = *t
	}
	var threads map[string]bool
	if t := s.sources.threads.Load(); t != nil {
		threads = (*t)()
	}
	return func(p incident.Incident, opened, closed time.Time) bool {
		if !opened.Before(p.Opened) && threads[p.ID] {
			return true
		}
		if trail == nil {
			return false
		}
		return slices.ContainsFunc(trail(p.ID), func(a DeliveryAttempt) bool {
			return a.Result == deliveredOK && !a.At.Before(opened) &&
				(closed.IsZero() || !a.At.After(closed.Add(lateSend)))
		})
	}
}

// SetDeliveryThreads sets the source of the incident IDs that have a
// saved thread reference at some channel.
func (s *Server) SetDeliveryThreads(src func() map[string]bool) {
	if src == nil {
		s.sources.threads.Store(nil)
		return
	}
	s.sources.threads.Store(&src)
}

// SetDeliveryTrail sets the delivery trail source; nil leaves "who was
// told" out of the incident page.
func (s *Server) SetDeliveryTrail(src func(id string) []DeliveryAttempt) {
	if src == nil {
		s.sources.trail.Store(nil)
		return
	}
	v := deliveryTrailSource(src)
	s.sources.trail.Store(&v)
}
