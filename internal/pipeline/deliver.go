package pipeline

import (
	"context"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/notification"
)

// heldAnnouncement is an announcement waiting for its investigation.
type heldAnnouncement struct {
	decision incident.Decision
	// decided is when the decision was made; the message is written for
	// that moment, whenever it is sent.
	decided time.Time
	// until is when it is sent without output.
	until time.Time
	// unsent is set while its investigation found no free slot and
	// still has to start (see retryUnsent).
	unsent bool
}

// deliver hands decisions to the sink in order, with the evidence
// investigation found. An announcement, or an update for a material
// change, whose investigation still runs is held for it; every other
// decision goes at once. A decision about a held incident first releases
// what is held, so people never hear an update before the news.
func (a *announcer) deliver(
	ctx context.Context, now time.Time, decisions []incident.Decision,
) {
	for _, d := range decisions {
		a.releaseHeld(ctx, d.Incident.ID)
		// A joint recovery's followers ride on their lead's message: a
		// held announcement of theirs goes first, as for the lead.
		for _, f := range a.joint[d.Incident.ID].followers {
			a.releaseHeld(ctx, f.Incident.ID)
		}
		if investigable(d) && a.hold(d, now) {
			continue
		}
		// A writer that panics on one decision loses that message only.
		contain("compose", "write", func() {
			a.send(ctx, a.withEvidence(d), now)
		})
		a.forgetEvidence(d)
	}
}

// investigable reports a decision worth fresh evidence: the first
// message, or an update because the incident changed materially or fails
// in a new way after a fix attempt. A cause revision carries the new
// cause already, and a resolve needs no logs.
func investigable(d incident.Decision) bool {
	return d.Action == incident.Announce ||
		(d.Action == incident.Update &&
			(d.Reason == incident.ReasonMaterialChange ||
				d.Reason == incident.ReasonFixStillFailing))
}

// hold holds announcement d until its investigation's result arrives or
// outputWait passes. It reports false when there is nothing to wait for.
func (a *announcer) hold(d incident.Decision, now time.Time) bool {
	var waits, unsent bool
	if !contain("investigate", "plan", func() {
		waits, unsent = a.awaitsEvidence(d, now)
	}) || !waits {
		return false
	}
	if d.Action == incident.Announce {
		// Persist it as not announced until delivery has it, so a
		// restart in the meantime announces it again instead of
		// losing it.
		a.incidents.HoldAnnouncement(d.Incident.ID)
	} else {
		// A held update is lost by a restart too; the record keeps
		// the fingerprint from before it so it is decided again.
		a.incidents.HoldUpdate(d.Incident.ID)
	}
	a.held = append(a.held, heldAnnouncement{
		decision: d, decided: now, until: now.Add(outputWait),
		unsent: unsent,
	})
	return true
}

// retryUnsent gives the held announcements whose investigation found no
// free slot another try, loudest tier first. A slot frees when a running
// investigation returns, and until the output wait ends the announcement
// can still carry the output. One that can no longer be investigated is
// sent at once. It reports whether it sent an announcement.
func (a *announcer) retryUnsent(ctx context.Context, now time.Time) bool {
	var waiting []heldAnnouncement
	for _, h := range a.held {
		if h.unsent {
			waiting = append(waiting, h)
		}
	}
	slices.SortStableFunc(waiting, func(x, y heldAnnouncement) int {
		return int(y.decision.Incident.Tier) - int(x.decision.Incident.Tier)
	})
	sent := false
	for _, h := range waiting {
		i := a.heldIndexOf(h.decision.Incident.ID)
		if i < 0 {
			continue
		}
		switch a.start(h.decision.Incident, now) {
		case started:
			a.held[i].unsent = false
		case slotBusy:
			return sent // no slot for the quieter ones either
		default:
			sent = a.sendHeld(ctx, a.takeHeld(i)) || sent
		}
	}
	return sent
}

// attachOutput keeps a finished investigation's result and sends the
// held announcement waiting for it. A result that comes after its
// announcement went is kept: the next update quotes it if it adds a new
// fact, but it never causes an update on its own. It reports whether it
// released an announcement, which changes the incident's saved state.
func (a *announcer) attachOutput(
	ctx context.Context, r investigationResult,
) bool {
	a.pool.received()
	if !a.storeResult(r) {
		return false
	}
	if i := a.heldIndexOf(r.id); i >= 0 {
		return a.sendHeld(ctx, a.takeHeld(i))
	}
	return false
}

// expireHeld sends, without output, every held announcement whose wait
// is over. It reports whether it sent one, which changes the incident's
// saved state.
func (a *announcer) expireHeld(ctx context.Context, now time.Time) bool {
	sent := false
	for len(a.held) > 0 && !a.held[0].until.After(now) {
		a.noteLate()
		sent = a.sendHeld(ctx, a.takeHeld(0)) || sent
	}
	return sent
}

// releaseHeld sends the held announcement of incident id, if any, without
// waiting for its output.
func (a *announcer) releaseHeld(ctx context.Context, id string) {
	if i := a.heldIndexOf(id); i >= 0 {
		a.noteLate()
		a.sendHeld(ctx, a.takeHeld(i))
	}
}

// nextHeld is when the oldest held announcement expires, or zero.
func (a *announcer) nextHeld() time.Time {
	if len(a.held) == 0 {
		return time.Time{}
	}
	return a.held[0].until
}

func (a *announcer) heldIndexOf(id string) int {
	for i, h := range a.held {
		if h.decision.Incident.ID == id {
			return i
		}
	}
	return -1
}

// takeHeld removes and returns held announcement i. Announcements are
// held in decision order, so held[0] always expires first.
func (a *announcer) takeHeld(i int) heldAnnouncement {
	h := a.held[i]
	a.held = append(a.held[:i], a.held[i+1:]...)
	return h
}

// dropHeld forgets the held announcements of incidents that resolved
// without a message: they have no story to start.
func (a *announcer) dropHeld(ids []string) {
	a.held = slices.DeleteFunc(a.held, func(h heldAnnouncement) bool {
		return slices.Contains(ids, h.decision.Incident.ID)
	})
}

// sendHeld sends a held decision and reports whether it did: an
// incident that resolved without a message has nothing to say.
func (a *announcer) sendHeld(ctx context.Context, h heldAnnouncement) bool {
	if a.incidents.ResolvedQuietly(h.decision.Incident.ID) {
		return false
	}
	a.incidents.ReleaseAnnouncement(h.decision.Incident.ID)
	a.incidents.ReleaseUpdate(h.decision.Incident.ID)
	// A panic loses this one message only. The hold is already
	// released, so a restart does not announce it again forever.
	contain("compose", "write-held", func() {
		a.send(ctx, a.withEvidence(h.decision), h.decided)
	})
	return true
}

// send writes the message for d as of at and hands both to the sink.
// A resolve whose fixing change is known says who fixed it and how. The
// first own message of an incident the startup summary listed is
// written as an announcement; the sink still gets the real decision.
func (a *announcer) send(
	ctx context.Context, d incident.Decision, at time.Time,
) {
	d = a.withWake(a.withKindNames(a.withChanges(d, at)), at)
	d = a.withTestPod(a.withShape(a.withReach(a.withCauseState(d))))
	d = a.withHeldBack(d)
	spoke := a.collect.SpokeOnItsOwn(d.Incident.ID)
	written := a.collect.Follow(d)
	listedBy := a.listedOnly(written, spoke)
	written.AsAnnounced = listedBy != ""
	d.AsAnnounced = written.AsAnnounced
	msg := a.write(written, at)
	msg.ChatCarrier = listedBy
	if movedWithoutThread(written, spoke) {
		msg.PagingOnly, msg.ChatCarrier = true, "roll-up"
	}
	if d.Reason == incident.ReasonTierLowered &&
		!d.Incident.EasedUnchanged() {
		// Lowers the alert a pager keeps by key; chat is not told. A
		// page lowered for being unchanged tells its thread too.
		msg.PagingOnly, msg.ChatCarrier = true, ""
	}
	if d.Reason == incident.ReasonIntroduced {
		// Says in chat what the listing only named; the pagers had
		// their own message (introduce.go).
		msg.SkipPaging = true
	}
	if written.Action == incident.Resolve && a.joint != nil {
		msg = a.withRecovered(ctx, written, msg, at)
	}
	if written.Action == incident.Announce {
		a.incidents.RecordSubject(d.Incident.ID, a.messages.Subject(written))
	}
	if d.PagedAlready {
		msg.SkipPaging = true
	}
	a.scopePaging(d, &msg)
	a.noteSent(d, msg)
	if d.Action == incident.Announce {
		a.saveBeforeHandoff(d.Incident.ID)
	}
	a.sink(ctx, d, msg)
}

// noteSent records what the message msg for d tells chat: a resolve
// that reached it, a listed incident that spoke on its own, and the
// fingerprint of an incident's own message, which an introduction
// must never repeat (incident.Manager.NoteSaid).
func (a *announcer) noteSent(d incident.Decision, msg notification.Message) {
	own := msg.Carrier == "" && !msg.PagingOnly
	if d.Action == incident.Resolve && own {
		a.collect.NoteResolveDelivered(d.Incident.ID)
		a.noteResolveTold(d, msg)
	}
	if d.Action != incident.Resolve && own {
		a.incidents.NoteSaid(d.Incident.ID, d.Incident.Digest)
	}
	a.collect.NoteSpoke(d, msg)
}

// listedOnly names the listing that alone announced the incident d
// resolves, when it never spoke on its own (spoke): people know it only
// from that listing, so the resolve speaks of what it named. Empty for
// any other decision.
func (a *announcer) listedOnly(d incident.Decision, spoke bool) string {
	if d.Action != incident.Resolve || spoke {
		return ""
	}
	return a.collect.ListedBy(d.Incident.ID)
}

// scopePaging keeps the paging providers' view of an incident whole: any
// message of its own reaches them and is remembered, and a resolve goes to
// them only when an announcement did. A resolve of an incident that only a
// digest, roll-up or summary carried would close an alert nobody opened.
// A message that takes to the page tier an incident the pagers heard
// below it raises the page under a second key (incident.RecordPagerTier).
func (a *announcer) scopePaging(
	d incident.Decision, msg *notification.Message,
) {
	id := d.Incident.ID
	if d.Action != incident.Resolve {
		if pageHeldBack(d) {
			// The page of this outage already went out and its resolve
			// closed it. Every later message (failing again, reminders,
			// material changes) is chat news; the pagers hear of it
			// again only when the tier itself rises to Page.
			msg.SkipPaging = true
			return
		}
		if msg.SkipPaging {
			// Chat only (an introduction): the pagers did not hear
			// it, so it opens nothing a later resolve must close.
			return
		}
		a.incidents.RecordPaged(id, true)
		msg.RaisesPage, msg.PageKeyed = a.incidents.RecordPagerTier(
			id, d.Incident.Tier == incident.Page)
		return
	}
	keyed := a.incidents.ClosePageKeys(id)
	if a.incidents.Paged(id) {
		a.incidents.RecordPaged(id, false)
		msg.PageKeyed = keyed
		return
	}
	msg.SkipPaging = true
	if msg.PagingOnly {
		// Paging was the only audience and it never heard of the
		// incident: nobody receives this, the audit log still records it.
		msg.PagingOnly = false
		msg.Carrier = "unannounced"
	}
}

// pageHeldBack reports a message of an incident whose page was held at
// notify (PageHeld) because the page of the same outage already went out.
// That page stays the one page of the outage: the incident pages again
// only when its tier is Page again.
func pageHeldBack(d incident.Decision) bool {
	return d.Action != incident.Resolve &&
		d.Incident.Delivery.PageHeld() && d.Incident.Tier != incident.Page
}

func (a *announcer) write(
	d incident.Decision, at time.Time,
) notification.Message {
	if fix := d.Incident.FixedBy; d.Action == incident.Resolve && fix != nil {
		return a.messages.WriteResolvedBy(d, at, *fix)
	}
	msg := a.messages.Write(d, at)
	// One nobody heard of has no thread: it closes for the
	// alert-tracking providers alone.
	if d.Action == incident.Resolve && d.Unannounced {
		msg.PagingOnly = true
	}
	return msg
}

// movedWithoutThread reports the resolve of an incident whose failures
// another incident took over, or that split, and that has no chat thread
// to edit: a roll-up carried its announcement and it never spoke on its
// own (spoke). It closes for the alert-tracking providers alone. One that
// did speak has a thread, which is edited to say "Moved: ..." or
// "Split: ...", like any other. A restored incident handed over after a
// restart (Handover) is no different: a roll-up told it, so it has no
// thread of its own.
func movedWithoutThread(d incident.Decision, spoke bool) bool {
	moved := d.Incident.SupersededBy != "" ||
		d.Reason == incident.ReasonApart
	return d.Action == incident.Resolve && moved &&
		d.Incident.Delivery.RolledUp() && !spoke
}

func (a *announcer) noteLate() {
	a.stats.late.Add(1)
	metrics.DefaultRegistry().IncInvestigation("late")
}
