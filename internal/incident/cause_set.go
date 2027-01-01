package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/rootcause"
)

// setCause replaces the cause of p. When that changes what the cause
// blames (its rule, its root or the change it names), the change is
// noted on the timeline and logged from and to, with why: the page must
// not change its story without a word. Adopting a first cause is the
// diagnosis itself, which the announcement states: it is neither noted
// nor logged.
func (p *Incident) setCause(
	now time.Time, to *rootcause.CauseRecord, why string,
) {
	from := p.Cause
	p.Cause = to
	if from == nil || sameBlame(from, to) {
		return
	}
	p.SetCauseWhy(why, now)
	if !p.newFlip(blamedBy(from)+">"+blamedBy(to), now) {
		return
	}
	text := "cause dropped: " + why
	if to != nil {
		text = "cause changed to " + describe(to.Root) + ": " + why
	}
	p.note(now, text)
	logLifecycle(p, "cause", "incident cause changed",
		"from", causeName(from), "to", causeName(to), "why", why)
}

// CauseWhy is why the cause told last was replaced, in a few plain
// words ("new evidence"), when that happened since the revision owed
// now was marked; empty when no change is known to be behind it.
func (p Incident) CauseWhy() string {
	if p.causeWhyAt.Before(p.Pending.revisedAt) {
		return ""
	}
	return p.causeWhy
}

// SetCauseWhy records why the cause was replaced, as of now.
func (p *Incident) SetCauseWhy(why string, now time.Time) {
	p.causeWhy, p.causeWhyAt = why, now
}

// causeFlip is a cause switch noted, "from>to", and when.
type causeFlip struct {
	flip string
	at   time.Time
}

// newFlip reports whether the switch is news to p, and remembers it.
// A cause that alternates with each crash of a member (the root itself,
// then a backend the root is) noted every switch: the timeline filled
// with the same two lines and lost its history, and the log repeated
// them all day. A switch noted less than PageRemindAfter ago is folded;
// the cause itself still moves. One that comes back later is noted
// again, so the timeline's last cause line names the cause now.
func (p *Incident) newFlip(flip string, now time.Time) bool {
	i := slices.IndexFunc(p.causeFlips, func(f causeFlip) bool {
		return f.flip == flip
	})
	if i >= 0 {
		if now.Sub(p.causeFlips[i].at) < PageRemindAfter {
			return false
		}
		p.causeFlips = slices.Delete(p.causeFlips, i, i+1)
	}
	p.causeFlips = append(p.causeFlips, causeFlip{flip: flip, at: now})
	if over := len(p.causeFlips) - toldCausesMax; over > 0 {
		p.causeFlips = p.causeFlips[over:]
	}
	return true
}

// blamedBy names what a cause blames: the rule and the root. A cause
// solved again with new counts or another change time in its words is
// the same cause: "from X to X" is never news.
func blamedBy(c *rootcause.CauseRecord) string {
	if c == nil {
		return ""
	}
	return c.Rule + "|" + c.Root.String()
}

// sameChangeWindow is how far apart two times of one object's change can
// be and still be the same change: a cause solved again may date the
// same rollout a little differently. Two releases of a workload are
// further apart than this.
const sameChangeWindow = 10 * time.Minute

// sameBlame reports whether two causes blame the same thing: the same
// rule and root, and the same change when both name one. A cause solved
// again with new counts or a re-dated change is the same cause ("from X
// to X" is never news); a later release of the same workload is not.
func sameBlame(a, b *rootcause.CauseRecord) bool {
	if blamedBy(a) != blamedBy(b) {
		return false
	}
	if a.Change == nil || b.Change == nil {
		return true
	}
	gap := a.Change.At.Sub(b.Change.At).Abs()
	return a.Change.Entity == b.Change.Entity && gap < sameChangeWindow
}

// causeName is a cause as a log value: its rule and root, or "none".
func causeName(c *rootcause.CauseRecord) string {
	if c == nil {
		return "none"
	}
	return c.Rule + " " + describe(c.Root)
}

// Why a cause was replaced or dropped, as the timeline and the log say.
const (
	whyCauseEvidence  = "new evidence"
	whyCauseRecovered = "the earlier cause recovered"
	whyCauseStale     = "newer evidence contradicts it"
	whyCauseOutlived  = "it recovered long ago and this still fails"
	whyCauseRefuted   = "the change it blamed was ruled out"
	whyCauseTooOld    = "the change it blamed is too old for this return"
)
