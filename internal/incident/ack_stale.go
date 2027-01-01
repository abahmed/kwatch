package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A stale acknowledgement is a kwatch.dev/ack annotation that was on the
// object before the incident opened: someone acknowledged an earlier
// incident and never removed it. It says nothing about this incident, so
// it is ignored: the incident reminds, releases a held page and pages a
// flapper as if the annotation were not there. To acknowledge the new
// incident, change the note or remove the annotation and set it again.
//
// "Before" is read from when kwatch first saw the annotation with its
// present note (the attribute's Since), against when the incident first
// opened: a reopen continues the same incident. A restart loses Since:
// the model is rebuilt, and every annotation looks new. So the incident
// remembers the objects whose annotation it ignored, from its first
// tick on, while it still settles, and after a restart their annotation
// stays ignored until it changes once the model is back.

// maxAckIgnored bounds the objects remembered per incident. Past it
// the incident remembers only that there were more (ackAll): after a
// restart every annotation seen while the model is rebuilt stays
// ignored, as a listed one would.
const maxAckIgnored = 16

// staleAck reports that the annotation on id, seen since since, is older
// than p and does not acknowledge it. An incident that is acknowledged
// keeps its acknowledgement: this only decides what may start one.
func (m *Manager) staleAck(
	p *Incident, id inventory.EntityID, since time.Time,
) bool {
	if p.Ack != nil {
		return false
	}
	listed := slices.Contains(p.ackIgnored, id)
	if m.olderThan(p, listed || p.ackAll, since) {
		if !listed {
			p.rememberStaleAck(id)
		}
		return true
	}
	if listed {
		p.ackIgnored = slices.DeleteFunc(slices.Clone(p.ackIgnored),
			func(other inventory.EntityID) bool { return other == id })
	}
	return false
}

// olderThan reports an annotation first seen at since that was there
// before p first opened. One known to be older (known) and seen again by
// listedFloor is still the old one.
func (m *Manager) olderThan(
	p *Incident, known bool, since time.Time,
) bool {
	if since.Before(firstOpening(p)) {
		return true
	}
	return known && !since.After(m.listedFloor(p))
}

// listedFloor is when the annotations kwatch lists at its start are all
// seen: the model of a restored p rebuilt (rebuildFloor), else kwatch's
// first look and the time its first sync takes. One seen by then may be
// older than it looks.
func (m *Manager) listedFloor(p *Incident) time.Time {
	if p.restored {
		return m.rebuildFloor()
	}
	if first := m.firstLook(); !first.IsZero() {
		return first.Add(startFindSlack)
	}
	return time.Time{}
}

// inheritStaleAcks makes the annotations the predecessor of p ignored,
// and the one that acknowledged it, known to p: left behind, they are
// older than p, even when a restart in between makes them look new.
func (p *Incident) inheritStaleAcks(previous *Incident) {
	known := slices.Clone(previous.ackIgnored)
	if a := previous.Ack; a != nil && !slices.Contains(known, a.On) {
		known = append(known, a.On)
	}
	p.ackAll = previous.ackAll || len(known) > maxAckIgnored
	p.ackIgnored = known[:min(len(known), maxAckIgnored)]
}

// firstOpening is when p first opened. A reopen moves Opened, but an
// annotation written since the first opening, such as during the
// recovery hold before the reopen, was written for p.
func firstOpening(p *Incident) time.Time {
	if !p.firstOpened.IsZero() && p.firstOpened.Before(p.Opened) {
		return p.firstOpened
	}
	return p.Opened
}

// keepFirstOpened remembers when p first opened, before a reopen moves
// Opened.
func (p *Incident) keepFirstOpened() {
	if p.firstOpened.IsZero() {
		p.firstOpened = p.Opened
	}
}

// noteStaleAcks reads the annotations of a settling p, so the ones older
// than p are remembered before a restart makes them look new: the
// announcement adopts only one written since p opened (adoptAck).
func (m *Manager) noteStaleAcks(p *Incident) {
	if p.Ack == nil {
		m.ackOn(p)
	}
}

// rememberStaleAck notes that the annotation on id was ignored, in the
// list while it has room and as ackAll once it is full.
func (p *Incident) rememberStaleAck(id inventory.EntityID) {
	if len(p.ackIgnored) >= maxAckIgnored {
		p.ackAll = true
		return
	}
	p.ackIgnored = append(slices.Clone(p.ackIgnored), id)
	logLifecycle(p, "ack", "ack annotation ignored: "+
		"older than the incident", "on", describe(id))
}
