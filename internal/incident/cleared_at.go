package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
)

// When a failure ended. A detector may keep a finding through a hold
// after its condition stopped (a node stall stays reported until its
// reading stayed low for ten minutes), so the incident begins recovering
// only when the hold ends. The hold and the resolve keep that timing;
// how long the incident failed counts to when its last failure ended
// (RecoveredAt), which ClearedAt records once such a finding leaves.
// Members the held finding explained stay until it leaves and move to
// their own causes at that moment: they were part of it only until it
// cleared. Without a held finding ClearedAt stays unset, and the end is
// when the incident began recovering, as always.

// heldLeft is the last held finding that left an incident: when it left
// and when it cleared. Not persisted: members it held leave at once.
type heldLeft struct{ at, cleared time.Time }

// noteEnded records that failing member s left p now: it ended when it
// cleared when its detector says so and it recovered, else now. One
// that moved or still fails in another way ended here now, unless a held
// finding left at this same moment: then it ended when that one cleared.
// ClearedAt keeps the latest end, as the last failure to end is when the
// incident stopped failing.
func (p *Incident) noteEnded(
	now time.Time, s detection.Finding, recovered bool,
) {
	if s.Advisory {
		return
	}
	if recovered && s.Clearing.After(p.Opened) && s.Clearing.Before(now) {
		p.heldLeft = heldLeft{at: now, cleared: s.Clearing}
		p.extendCleared(s.Clearing)
		if p.lastEnd.After(p.Opened) {
			p.extendCleared(p.lastEnd)
		}
		return
	}
	end := now
	if !recovered && p.heldLeft.at.Equal(now) {
		end = p.heldLeft.cleared
	}
	p.lastEnd = later(p.lastEnd, end)
	if p.ClearedAt.After(p.Opened) {
		p.extendCleared(end)
	}
}

// extendCleared moves ClearedAt to end when end is later.
func (p *Incident) extendCleared(end time.Time) {
	if !p.ClearedAt.After(p.Opened) || end.After(p.ClearedAt) {
		p.ClearedAt = end
	}
}

// later is the later of a and b.
func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// clearedAt is ClearedAt when it says when p stopped failing: after it
// opened, before end (when it began recovering or resolved), with no
// failure left in it.
func (p Incident) clearedAt(end time.Time) (time.Time, bool) {
	c := p.ClearedAt
	if !c.After(p.Opened) || !c.Before(end) || hasFailingMember(&p) {
		return time.Time{}, false
	}
	return c, true
}

// keepClearedAt drops ClearedAt from p, which is resolving, when it still
// has a failure: that one did not end, so no departure says when p
// stopped failing, now or after its members are placed elsewhere.
func (p *Incident) keepClearedAt() {
	if hasFailingMember(p) {
		p.ClearedAt = time.Time{}
	}
}
