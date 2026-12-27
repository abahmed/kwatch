package dashboard

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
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
// reference has no time, so it proves the current occurrence only. It
// reads each key of the trail once: make one for each request. It is not
// safe for concurrent use.
func (s *Server) proof() provenFunc {
	var trail deliveryTrailSource
	if t := s.sources.trail.Load(); t != nil {
		trail = onceEach(*t)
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
			if a.At.Before(opened) ||
				!closed.IsZero() && a.At.After(closed.Add(lateSend)) {
				return false
			}
			return a.Result == deliveredOK ||
				a.Result == carriedResult && carrierSent(trail, a)
		})
	}
}

const (
	carriedResult = "carried"
	// earlySend allows for a carrier queued just before the entry that
	// names it was written.
	earlySend = time.Minute
	// digestWindow is announce.DigestWindow.
	digestWindow = 30 * time.Minute
)

// onceEach is trail, reading each key only once.
func onceEach(trail deliveryTrailSource) deliveryTrailSource {
	read := map[string][]DeliveryAttempt{}
	return func(id string) []DeliveryAttempt {
		out, ok := read[id]
		if !ok {
			out = trail(id)
			read[id] = out
		}
		return out
	}
}

// carrierSent reports an accepted send of the carrier that a "carried"
// entry names, around the time of the entry. A digest waits for its
// window before it is sent.
func carrierSent(trail deliveryTrailSource, c DeliveryAttempt) bool {
	wait := lateSend
	if c.Carrier == "digest" {
		wait += digestWindow
	}
	key := notification.CarrierTrailKey(c.Carrier)
	return slices.ContainsFunc(trail(key), func(a DeliveryAttempt) bool {
		return a.Result == deliveredOK &&
			!a.At.Before(c.At.Add(-earlySend)) &&
			!a.At.After(c.At.Add(wait))
	})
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
