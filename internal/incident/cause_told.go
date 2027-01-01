package incident

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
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
	// said is what the last message stated (said.go).
	said said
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
	// lapsed is, per failing object, when its failures began to point
	// away from the incident (lapsedAway). Not persisted, as candidate:
	// after a restore each count starts over.
	lapsed map[inventory.EntityID]time.Time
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

// chainPrefix opens the identity of a cause that blames another object
// of the root's own workload chain, before the reasons seen
// (causeOwnIdentity).
const chainPrefix = "chain:"

// chainSeen is id, a chain identity, or the one told last when that one
// lists every reason of id: none is new. The reasons seen are not
// persisted (Incident.causeFindings), so after a restart a reason that
// aged out is missing from id, though it was seen and told.
func (c *causeMemory) chainSeen(id string) string {
	told, ok := strings.CutPrefix(c.last, chainPrefix)
	if !ok || strings.Contains(told, ";") {
		return id
	}
	seen := strings.Split(told, ",")
	for _, reason := range strings.Split(
		strings.TrimPrefix(id, chainPrefix), ",") {
		if reason != "" && !slices.Contains(seen, reason) {
			return id
		}
	}
	return c.last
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
	if ownAnswerOf(p) != "" {
		p.causes.remember(causeHash(ownAnswer))
	}
}

// releaseSaid reports a cause that blames the root's own release while the
// previous version still serves. The message said "the new version fails"
// before any cause was found: that the release is the cause repeats it.
func releaseSaid(p *Incident) bool {
	c := p.Cause
	return p.PreviousServes && c != nil && c.Change != nil &&
		c.Root == p.Root && c.Change.Entity == p.Root
}

// containerFails reports a container that is a failing member: that its
// release restarts more than the one before only counts what p already
// says of it.
func containerFails(p *Incident) bool {
	for key, s := range p.Members {
		if key.Entity.Kind == kube.KindContainer && !s.Advisory {
			return true
		}
	}
	return false
}

// repeatable are findings of the root that may only count what p says of
// it already, though they come later.
var repeatable = []string{
	reasons.ReleaseRegression, reasons.CronJobNoRecentSuccess,
}

// unsaidFindings drops, from the "entity=reason" pairs of a cause, the
// root's repeatable findings that p says already (restated).
func (p *Incident) unsaidFindings(pairs []string) []string {
	out := pairs
	for _, reason := range repeatable {
		said := p.Root.String() + "=" + reason
		if !slices.Contains(out, said) || !restatedOnce(p, reason) {
			continue
		}
		out = slices.DeleteFunc(slices.Clone(out), func(pair string) bool {
			return pair == said
		})
	}
	return out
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
	if p.causes.known && p.causes.last == "" && releaseSaid(p) {
		return ""
	}
	if answers(p) {
		return ownAnswer + ownAnswerOf(p)
	}
	if id == "" && p.Cause != nil &&
		slices.Contains(p.causes.told, causeHash(selfCause)) {
		return p.causes.last
	}
	if blamesSameChange(p.causes.last, id) {
		return p.causes.last
	}
	return p.causes.part(id)
}

// blamesSameChange reports two causes that blame one change of one object by
// different rules: a release that added a probe is told once, whether the
// probe is found too impatient or, once it says more, in the wrong
// protocol.
func blamesSameChange(told, now string) bool {
	a, b := strings.Split(told, ";"), strings.Split(now, ";")
	return len(a) == 4 && len(b) == 4 && a[0] != b[0] &&
		a[1] == b[1] && a[3] == b[3] && a[3] != ""
}
