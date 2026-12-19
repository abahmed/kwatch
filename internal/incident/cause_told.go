package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"time"
)

// toldCausesMax bounds the causes an incident remembers telling.
const toldCausesMax = 8

// causeMemory keeps a cause that flips back and forth from being news.
// The solver may blame a release, then a startup setting, then no rule
// at all, for the same failures, one evaluation after another; each flip
// changed the fingerprint and sent a "material change" about nothing.
//
// The rule: the cause part of the fingerprint stays the one last told
// unless the cause now is one never told for this incident and has held
// for CauseHold, seen on at least two evaluations. The first cause found
// after none was told is news at once. No cause counts as a cause here:
// the explanation may have moved off the cause record (a called backend,
// say), which is news once it holds. A cause told before is never news
// again by itself; a tier rise, new reasons, impact growth and every
// other part of the fingerprint count as before.
type causeMemory struct {
	// told are hashes of the causes told, oldest first.
	told []string
	// last is the cause of the last told fingerprint; known says it
	// was recorded (an incident from an older kwatch has none until its
	// next message or its restore).
	last  string
	known bool
	// candidate is the cause seen at the latest evaluation, since when,
	// and whether it has held long enough to be news.
	candidate string
	since     time.Time
	held      bool
	// ownTold are the "root=reason" pairs of the root's own findings
	// that were members when a message was sent (noteOwnTold). Not
	// persisted, as Incident.causeFindings.
	ownTold map[string]struct{}
}

func causeHash(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:hashBytes])
}

// note records the cause seen at one evaluation.
func (c *causeMemory) note(id string, now time.Time) {
	if id != c.candidate || c.since.IsZero() {
		c.candidate, c.since, c.held = id, now, false
		return
	}
	c.held = now.After(c.since) && now.Sub(c.since) >= CauseHold
}

// holdDue is when the candidate cause has held for CauseHold and so
// becomes news, while that is awaited: a cause never told, seen now, that
// differs from the one told last. Without a timer for it the news came
// at the first evaluation after that moment, whichever wake came by.
func (c *causeMemory) holdDue() (time.Time, bool) {
	if !c.known || c.last == "" || c.held || c.since.IsZero() ||
		c.candidate == c.last {
		return time.Time{}, false
	}
	if c.candidate != "" &&
		slices.Contains(c.told, causeHash(c.candidate)) {
		return time.Time{}, false
	}
	return c.since.Add(CauseHold), true
}

// part is the cause identity the fingerprint reads for id, the cause now.
// A cause found while none is told is news at once, unless it was told
// before: X, then no cause, then X again is a flip, not news.
func (c *causeMemory) part(id string) string {
	if !c.known || id == c.last {
		return id
	}
	told := id != "" && slices.Contains(c.told, causeHash(id))
	if c.last == "" && !told {
		return id
	}
	// No cause is never "told before": what explains the incident then
	// lives elsewhere and may differ from the last time.
	if told ||
		id != c.candidate || !c.held {
		return c.last
	}
	return id
}

// record keeps part as the cause told now.
func (c *causeMemory) record(part string) {
	c.last, c.known = part, true
	c.remember(causeHash(part))
}

// remember adds h to the causes told, keeping the newest toldCausesMax.
func (c *causeMemory) remember(h string) {
	if slices.Contains(c.told, h) {
		return
	}
	// A new slice: snapshots may share the old one.
	told := append(slices.Clone(c.told), h)
	if len(told) > toldCausesMax {
		told = told[len(told)-toldCausesMax:]
	}
	c.told = told
}

// selfCause marks, among the causes told, a cause that blames the root
// itself and adds nothing. Its identity is empty, like no cause at all,
// so it needs a mark of its own; the fingerprint never reads it.
const selfCause = "self:"

// recordCause keeps the cause of the message p sends now as told.
func (p *Incident) recordCause() {
	p.noteOwnTold()
	id := causeIdentity(p)
	p.causes.record(id)
	if id == "" && p.Cause != nil {
		p.causes.remember(causeHash(selfCause))
	}
}

// causePart is the cause identity p's fingerprint reads.
//
// A cause that blames the root itself and adds nothing has an empty
// identity (causeOwnIdentity), but it is no lost cause: the reasoning
// still explains the incident, from the root this time. Once told, the
// blame moving back to the root from a pod of its own workload is no
// news, so the cause told last stays. The first time, it is news once
// it holds, as any cause.
func (p *Incident) causePart() string {
	id := causeIdentity(p)
	if id == "" && p.Cause != nil &&
		slices.Contains(p.causes.told, causeHash(selfCause)) {
		return p.causes.last
	}
	return p.causes.part(id)
}
