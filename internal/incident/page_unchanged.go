package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/format"
)

// A page nothing changes for PageUnchangedFor is no longer urgent: the
// people it woke know of it, and waking them again tells them nothing.
// It is lowered to a notification once, with one short update, and is
// reminded of weekly from then on, like any other notification. The
// failure it had then is kept (Marks.PageEased): a new or worse one, a
// new release or a new cause, pages again as a rise does. Unlike the
// fall to the digest (reassess.go), this one does not wait for the
// workload to serve: it still fails, only nothing about it is new.

// levelPageUnchanged is the level code of a page lowered for being
// unchanged (level.go).
const levelPageUnchanged = "page-unchanged"

// EasedUnchanged reports a page lowered to a notification because its
// failure did not change for PageUnchangedFor.
func (p Incident) EasedUnchanged() bool { return p.marks.PageEased != "" }

// easedKey is what p's failure looks like apart from its tier and
// state: the fingerprint of p as an open notification. It grows with a
// new reason, a wider impact, a new cause or a fix attempt, never with
// a recovery.
func easedKey(p *Incident) string {
	tier, state := p.Tier, p.State
	p.Tier, p.State = Notify, Open
	key := fingerprint(p)
	p.Tier, p.State = tier, state
	return key
}

// stillEased reports a page lowered for being unchanged whose failure is
// still the one it had then.
func stillEased(p *Incident) bool {
	return p.marks.PageEased != "" && easedKey(p) == p.marks.PageEased
}

// pageUnchanged reports an open page told to people whose failure had
// no news for PageUnchangedFor (unchangedSince), once easeDue.
func (m *Manager) pageUnchanged(p *Incident, now time.Time) bool {
	if p.State != Open || p.Tier != Page || !wasAnnounced(p) ||
		p.Announced.IsZero() || p.Delivery.PageHeld() ||
		m.inGrace(p, now) {
		return false
	}
	due, ok := m.easeDue(p)
	return ok && !now.Before(due)
}

// easeDue is when a page with no news is lowered: PageUnchangedFor
// after its failure last changed, at its next reminder, which the
// lowering's update takes the place of. The cadence stays the page's:
// the lowering adds no message.
func (m *Manager) easeDue(p *Incident) (time.Time, bool) {
	since := unchangedSince(p)
	if since.IsZero() {
		return time.Time{}, false
	}
	due := since.Add(PageUnchangedFor)
	if remind, ok := m.reminderDeadline(p); ok && remind.After(due) {
		due = remind
	}
	return due, true
}

// easeUnchangedPage lowers a page whose failure did not change for
// PageUnchangedFor to a notification, and forgets an earlier lowering
// once the failure changed (the rise then pages as usual). The pagers
// are owed loweredStep's update, which also tells the thread; it is the
// reminder due then, so the weekly one follows it.
func (m *Manager) easeUnchangedPage(p *Incident, now time.Time) {
	if p.marks.PageEased != "" && !stillEased(p) {
		p.marks.PageEased = ""
	}
	if !m.pageUnchanged(p, now) {
		return
	}
	p.marks.PageEased = easedKey(p)
	base, why := tierWhy(p)
	computed := m.override.apply(p, base)
	if computed >= Page {
		p.marks.PageEased = ""
		return
	}
	m.setTier(p, computed, now, "unchanged for "+unchangedDays())
	if p.Delivery.SentTier() >= Page {
		p.Pending.lowered = true
		p.Reminded = now
	}
	p.noteLevel(m.levelFor(p, base, why, computed))
	p.note(now, "tier lowered: failing unchanged for "+unchangedDays())
}

// unchangedDays says PageUnchangedFor in words: "7 days".
func unchangedDays() string {
	return spokenDays(int(PageUnchangedFor / format.Day))
}

// easeDeadline is when an open page is next judged for being unchanged.
func (m *Manager) easeDeadline(p *Incident) (time.Time, bool) {
	if p.State != Open || p.Tier != Page || p.Delivery.PageHeld() {
		return time.Time{}, false
	}
	return m.easeDue(p)
}
