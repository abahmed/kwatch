package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// State flags of an Incident: who sets each, who clears it, what it means.
// The delivery-facing ones live in Delivery and Pending (below) and
// change only through their methods.
//
//	Delivery.paged        MarkPaged on any own message; ClosePage on a
//	                      resolve sent to pagers. Alert open at pagers.
//	Delivery.pageHeld     HoldAtNotify (holdRepeatedPage, reopen); never
//	                      cleared. A repeated page notifies instead.
//	Delivery.rolledUp     MarkRolledUp; never cleared. A roll-up carried
//	                      it, so more failing pods are news.
//	Delivery.sentTier,
//	sentGrowth            RecordSent in decide, replaced by the next one:
//	                      what people were last told.
//	Delivery.lastMaterial MarkMaterial; spaces material updates.
//	Pending.reopenedAt    ScheduleReopenUpdate (reopen); ClearReopen
//	                      (reopenUpdate, resolve). "failing again" is due.
//	Pending.revised       MarkRevised (cause revision); ClearRevised
//	                      (revisedStep). Say "cause revised" once.
//	decided               set by decide, replaced by the next one.
//	refingerprint (Manager): restored incidents adopting a fingerprint.

// Delivery is what people have been told about an incident and how it
// reached them. Its fields change only through the methods below, so
// each flag has one writer to look for. Export and restored
// (persist.go) keep paged, pageHeld, flapPaged, rolledUp and podPeak;
// a restored announced incident takes sentTier from its saved tier, so
// a rise is still news. sentGrowth and lastMaterial are not kept: after
// a restart the first material update is not spaced by MaterialGap, and
// the sent size is adopted again (adoptFingerprints, flapGrew), so that
// costs no message.
type Delivery struct {
	// paged: the alert is open at the paging providers.
	paged bool
	// pageHeld: a repeated page was suppressed, so it notifies instead.
	pageHeld bool
	// rolledUp: a roll-up or the startup summary carried the announcement.
	rolledUp bool
	// podPeak: most distinct pods failing at once since the roll-up.
	podPeak int
	// sentTier is the tier of the latest decision.
	sentTier Tier
	// priorTier is the tier of the decision before it, when this run
	// decided one (priorKnown); a restart forgets it.
	priorTier  Tier
	priorKnown bool
	// sentKnown: this run has decided at least once, or the incident
	// was restored as told.
	sentKnown bool
	// sentGrowth is growthKey at the latest decision.
	sentGrowth string
	// lastMaterial is when the last material-change update was decided.
	lastMaterial time.Time
	// demoted: the incident fell from the notify tier to the digest
	// tier while its thread was open (see reassess).
	demoted bool
	// flapPaged: the update that told the pagers the held page keeps
	// coming back was decided (see pagesFlapper). Persisted, so a
	// restart does not allow a second one.
	flapPaged bool
	// recurring: the incident came back RecurringReturns times in its
	// run of returns and now alerts quietly (see recurring.go).
	// recurringSaid: the one message that says so was decided.
	// Both are persisted.
	recurring, recurringSaid bool
}

// Recurring reports an incident that keeps coming back: its returns
// are short updates of its thread and lines of the digest.
func (d *Delivery) Recurring() bool { return d.recurring }

// MarkRecurring marks the incident as one that keeps coming back.
func (d *Delivery) MarkRecurring() { d.recurring = true }

// Demoted reports an incident that fell to the digest tier after it was
// announced above it: its thread is still open.
func (d *Delivery) Demoted() bool { return d.demoted }

// MarkDemoted records the fall; never cleared, so the thread keeps
// hearing the incident's resolve.
func (d *Delivery) MarkDemoted() { d.demoted = true }

// OpenAtPagers reports an alert open at the paging providers.
func (d *Delivery) OpenAtPagers() bool { return d.paged }

// MarkPaged records that a message of its own opened the alert, so its
// resolve must reach the pagers too.
func (d *Delivery) MarkPaged() { d.paged = true }

// ClosePage records that the resolve closed the alert, so nothing more
// goes to the pagers.
func (d *Delivery) ClosePage() { d.paged = false }

// PageHeld reports a repeated page that notifies instead of paging.
func (d *Delivery) PageHeld() bool { return d.pageHeld }

// HoldAtNotify records a suppressed repeated page; never cleared, so the
// incident keeps the page's reminders and history.
func (d *Delivery) HoldAtNotify() { d.pageHeld = true }

// ReleasePageHold ends the suppression of a repeated page that kept
// failing, so the incident may page again.
func (d *Delivery) ReleasePageHold() { d.pageHeld = false }

// RolledUp reports an announcement a roll-up or summary carried.
func (d *Delivery) RolledUp() bool { return d.rolledUp }

// MarkRolledUp records the carry and adopts the current pod count, so
// the adoption itself does not read as growth.
func (d *Delivery) MarkRolledUp(pods int) {
	d.rolledUp, d.podPeak = true, pods
}

// PodPeak is the most pods that failed at once since the roll-up.
func (d *Delivery) PodPeak() int { return d.podPeak }

// RaisePodPeak keeps the peak growing only, so the fingerprint sees
// growth and never a dip.
func (d *Delivery) RaisePodPeak(pods int) { d.podPeak = max(d.podPeak, pods) }

// SentTier is the tier people were last told.
func (d *Delivery) SentTier() Tier { return d.sentTier }

// SentGrowth is the failure size people were last told.
func (d *Delivery) SentGrowth() string { return d.sentGrowth }

// RecordSent remembers what a decision told people, to tell news from
// churn at the next one.
func (d *Delivery) RecordSent(tier Tier, growth string) {
	d.priorTier, d.priorKnown = d.sentTier, d.sentKnown
	d.sentTier, d.sentGrowth, d.sentKnown = tier, growth, true
}

// TierRaised reports that the latest decision put the incident in a
// louder tier than the one before it, so its message can say it got
// worse. A decision after a restart has nothing to compare with.
func (d *Delivery) TierRaised() bool {
	return d.priorKnown && d.sentTier > d.priorTier
}

// AdoptGrowth sets the remembered size when none is known (a restored
// incident), so it says nothing until the failure outgrows it.
func (d *Delivery) AdoptGrowth(growth string) { d.sentGrowth = growth }

// LastMaterial is when the last material-change update was decided.
func (d *Delivery) LastMaterial() time.Time { return d.lastMaterial }

// MarkMaterial spaces material updates by MaterialGap.
func (d *Delivery) MarkMaterial(now time.Time) { d.lastMaterial = now }

// Pending is follow-up work an incident still owes its thread. Fields
// change only through the methods below.
type Pending struct {
	// reopenedAt: a resolved page came back; its "failing again" update
	// is due. Zero once sent.
	reopenedAt time.Time
	// leftFrom: the reopen is a failure that never stopped coming back
	// from the incident of this root, which it was closed into
	// (reclaim.go). Zero for a failure that recovered and returned.
	leftFrom inventory.EntityID
	// revised: the next update should say the cause was revised, once
	// the new cause held since revisedAt for the revise settle.
	revised   bool
	revisedAt time.Time
	// replaced: the revision swapped one known cause for another, as
	// opposed to finding a cause where none was known.
	replaced bool
	// told: the roots of the cause people last heard of, kept by the
	// first revision owed since then (toldKept). In memory only: after a
	// restart an owed revision is sent as before.
	told     []inventory.EntityID
	toldKept bool
	// lowered: a page eased (easePage) is owed loweredStep's update to
	// the pagers. In memory only: after a restart the incident's next
	// message carries its tier.
	lowered bool
	// reshaped: the diagnosis changed in a way the problem key does
	// not show (a member moved to another incident, a cause its own
	// evidence no longer holds was dropped); a new title is due.
	// stepsFor is the cause and members the stored steps were written
	// for (stepsKey). Both in memory only.
	reshaped bool
	stepsFor string
	// carried: a reopen kept the cause of the occurrence before it,
	// for the first solve of the return to judge (cause_carried.go).
	// In memory only: the reopen and that solve are one attach.
	carried bool
	// titledFor is the member set and roots the problem title was
	// written for (problem_members.go). goneFailing is the object whose
	// deletion took the last failing member, until the incident fails
	// again (deleted_failing.go). Both in memory only.
	titledFor   *titleSet
	goneFailing inventory.EntityID
	// subjectChecked: the title's subject was set in this session or
	// checked once since the restore (problem_subject.go).
	// subjectDeferred: the check waits for the restore grace to end.
	// savedBack are the saved members back in this run. In memory only.
	// fellOnly: the revision owed is only that the tier fell (MarkLowered).
	fellOnly        bool
	subjectChecked  bool
	subjectDeferred bool
	savedBack       map[inventory.EntityID]bool
	// newFailure is what fails since a fix attempt and did not before;
	// set only on the update that says so.
	newFailure *detection.Finding
	// parts are what recovered and what still fails; set only on a
	// reminder.
	parts *Parts
	// errorsRead are the error texts already normalised (past_error.go),
	// so each look at a large incident does not read them all again.
	errorsRead map[string]struct{}
}

// Parts are the workloads that recovered and those that still fail, on a
// reminder of an incident that has both, else nil.
func (p *Pending) Parts() *Parts { return p.parts }

// MarkNewFailure sets the failure the update after a fix attempt tells.
func (p *Pending) MarkNewFailure(f *detection.Finding) { p.newFailure = f }

// NewFailure is the failure that began after a fix attempt, on the update
// that tells it, else nil.
func (p *Pending) NewFailure() *detection.Finding { return p.newFailure }

// ScheduleReopenUpdate owes a "failing again" update, due after the
// members settle.
func (p *Pending) ScheduleReopenUpdate(now time.Time) {
	p.reopenedAt, p.leftFrom = now, inventory.EntityID{}
}

// ScheduleLeftUpdate owes the "failing again" update of a failure that
// never stopped: it left the incident of from, which it was closed
// into, while still failing (reclaim.go).
func (p *Pending) ScheduleLeftUpdate(now time.Time, from inventory.EntityID) {
	p.reopenedAt, p.leftFrom = now, from
}

// markCarried notes that a reopen kept the cause of the occurrence
// before it.
func (p *Pending) markCarried() { p.carried = true }

// takeCarried reports a carried cause not judged yet, once.
func (p *Pending) takeCarried() bool {
	was := p.carried
	p.carried = false
	return was
}

// ClearReopen drops the owed update: it was sent, or the resolve
// made it moot.
func (p *Pending) ClearReopen() {
	p.reopenedAt, p.leftFrom = time.Time{}, inventory.EntityID{}
}

// LeftFrom is the root of the incident the reopened failure left while
// still failing; zero when it recovered and came back. The "failing
// again" update reads it to say the failure never stopped.
func (p *Pending) LeftFrom() inventory.EntityID { return p.leftFrom }

// ReopenOwed reports a "failing again" update not yet sent.
func (p *Pending) ReopenOwed() bool { return !p.reopenedAt.IsZero() }

// ReopenDueAt is when the owed update may go out, given the settle.
func (p *Pending) ReopenDueAt(settle time.Duration) time.Time {
	return p.reopenedAt.Add(settle)
}

// DueReopenUpdate reports an owed update whose settle has passed.
func (p *Pending) DueReopenUpdate(now time.Time, settle time.Duration) bool {
	return !now.Before(p.ReopenDueAt(settle))
}

// MarkRevised owes a "cause revised" update, due after the settle.
func (p *Pending) MarkRevised(now time.Time) {
	if !p.revised {
		p.told, p.toldKept = nil, false
	}
	p.revised, p.revisedAt, p.replaced = true, now, false
	p.fellOnly = false
}

// KeepTold remembers roots as the cause people last heard of, unless a
// revision owed earlier already did: a second move before the update
// goes out must not make an unsent root look told. No roots means no
// cause was told.
func (p *Pending) KeepTold(roots ...inventory.EntityID) {
	if !p.toldKept {
		p.told, p.toldKept = roots, true
	}
}

// MarkLowered says the owed revision is only that the tier fell. A failure
// that comes back before it is sent (a controller that retries, and is
// not failing while it does) leaves nothing to say.
func (p *Pending) MarkLowered() { p.fellOnly = true }

// WasTold reports whether root stated the cause people last heard of.
func (p *Pending) WasTold(root inventory.EntityID) bool {
	return slices.Contains(p.told, root)
}

// MarkReplaced notes that the owed revision replaces a cause that was
// known before, so its update says "changed" and not "now known".
func (p *Pending) MarkReplaced() { p.replaced = true }

// CauseReplaced reports that the revision swapped one known cause for
// another. It stays set after ClearRevised, for the update's wording.
func (p *Pending) CauseReplaced() bool { return p.replaced }

// ClearRevised drops the owed update: it is being sent now.
func (p *Pending) ClearRevised() { p.revised = false }

// RevisedOwed reports a "cause revised" update not yet sent.
func (p *Pending) RevisedOwed() bool { return p.revised }

// RevisedDueAt is when the owed revise update may go out.
func (p *Pending) RevisedDueAt(settle time.Duration) time.Time {
	return p.revisedAt.Add(settle)
}

// Paging state has three questions, each with one helper:
//   - p.Tier == Page: it pages right now (used by delivery and compose).
//   - isPage: it is at the page tier, or is a repeated page held at
//     notify (pageHeld). Reminders, reopening and history treat both alike.
//   - reachedPaging: it is, or was, a page. isPage plus "a page message
//     reached the paging providers" (Paged).

// isPage reports an incident at the page tier, or held at notify because
// a page of the same failure just resolved (see repeatsPage).
func isPage(p *Incident) bool {
	return p.Tier == Page || p.Delivery.PageHeld()
}

// reachedPaging reports an incident that is, or was, a page: its alert
// is open at the paging providers, or held at notify after paging. Its
// resolve closes that alert, so it is never dropped or demoted.
func reachedPaging(p *Incident) bool {
	return isPage(p) || p.Delivery.OpenAtPagers()
}
