package pipeline

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/scope"
)

// An incident people were told about can be held back afterwards: a
// silence rule or a maintenance annotation starts to match its failures,
// or someone acknowledges it. Its recovery is still posted in the same
// thread (the announcement's verdict is remembered, see judge), and says
// what held it back, so a thread that went quiet does not end on an
// unexplained "healthy again". An incident nobody was told about stays
// quiet. The pagers are unaffected: the resolve closes the alert they
// opened, as for any incident.

// HoldScope is a FindingScope that can say what keeps a finding out.
type HoldScope interface {
	Hold(model inventory.Reader, sig detection.Finding) string
}

// IncidentHold returns the HeldBy function: why every finding of an
// incident, and of its root, is out of scope now (judgedFindings: the
// configuration risks riding along a failure do not count). ok is false
// when there is nothing to judge (no findings left) or when any finding
// is in scope.
func IncidentHold(
	model inventory.Reader, scoped HoldScope,
) func(incident.Incident) (incident.HeldWhy, bool) {
	return func(p incident.Incident) (incident.HeldWhy, bool) {
		return holdOf(model, scoped, judgedFindings(p))
	}
}

// heldNow is the digest's Quiet function: whether heldBy holds an
// incident back now. The verdict on a delivered announcement keeps a
// told incident in scope for good (IncidentScope), so only this can
// quiet the daily lines of a failure that a silence or a maintenance
// window covers after people were told. nil without heldBy.
func heldNow(
	heldBy func(incident.Incident) (incident.HeldWhy, bool),
) func(incident.Incident) bool {
	if heldBy == nil {
		return nil
	}
	return func(p incident.Incident) bool {
		_, held := heldBy(p)
		return held
	}
}

// holdOf is the hold shared by all findings: maintenance when any of
// them is under maintenance, else silenced.
func holdOf(
	model inventory.Reader, scoped HoldScope, findings []detection.Finding,
) (incident.HeldWhy, bool) {
	why := incident.HeldSilenced
	for _, f := range findings {
		switch scoped.Hold(model, f) {
		case "":
			return "", false
		case scope.HoldMaintenance:
			why = incident.HeldMaintenance
		}
	}
	return why, len(findings) > 0
}

// heldState is a hold the announcer saw on a told incident.
type heldState struct {
	why   incident.HeldWhy
	since time.Time
}

// holdEvery bounds how often the told incidents are asked what holds
// them back, as rescopeEvery bounds the other scope question.
const holdEvery = rescopeEvery

// noteHolds asks what holds each told incident back, at most once per
// holdEvery, and remembers it until the incident resolves. A hold
// that ended is forgotten. An incident with no findings left (it is
// recovering) keeps what it had.
func (a *announcer) noteHolds(now time.Time) {
	if a.heldBy == nil || (!a.heldAt.IsZero() &&
		now.Before(a.heldAt.Add(holdEvery))) {
		return
	}
	a.heldAt = now
	live := map[string]bool{}
	for _, p := range a.incidents.ToldLive() {
		live[p.ID] = true
		why, ok := a.heldBy(p)
		switch cur, had := a.holds[p.ID]; {
		case ok && (!had || cur.why != why):
			a.setHeld(p.ID, heldState{why: why, since: now})
		case !ok && len(p.Members) > 0:
			delete(a.holds, p.ID)
		}
	}
	for id := range a.holds {
		if !live[id] {
			delete(a.holds, id)
		}
	}
}

func (a *announcer) setHeld(id string, h heldState) {
	if a.holds == nil {
		a.holds = map[string]heldState{}
	}
	a.holds[id] = h
}

// withHeldBack says on a resolve what held its incident back: a silence
// or maintenance the announcer saw, else the acknowledgement it carries.
func (a *announcer) withHeldBack(d incident.Decision) incident.Decision {
	if d.Action != incident.Resolve {
		return d
	}
	if h, ok := a.holds[d.Incident.ID]; ok {
		d.Facts.HeldBack = &incident.HeldBack{Why: h.why, Since: h.since}
	} else if ack := d.Incident.Ack; ack != nil {
		d.Facts.HeldBack = &incident.HeldBack{
			Why: incident.HeldAcknowledged, Since: ack.Since,
			Note: ack.Note}
	}
	delete(a.holds, d.Incident.ID)
	return d
}
