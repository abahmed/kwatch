package incident

// Told reports an incident some message reached: an announcement, an
// update or a page that is still open at the pagers. A restored record
// keeps it (Record.Unheard).
func (p Incident) Told() bool {
	return p.sent.told || p.Delivery.OpenAtPagers()
}

// Untold reports an incident that no message reached and none is on its
// way: it settled, recovered or moved before alerting, or its
// announcement was dropped before it went out (a digest blip that
// recovered before the digest, see Manager.DropAnnouncement). The
// dashboard shows it as such and counts it as no page or notification,
// and the weekly summary leaves it out. Once the scope let an
// announcement in (ScopeIn), the sent mark says whether it went out; a
// held one is on its way. One the scope kept out or never judged still
// counts as announced.
func (p Incident) Untold() bool {
	if p.Told() || p.Held {
		return false
	}
	return p.Announced.IsZero() || p.Scope == ScopeIn
}

// DigestBound reports an open incident whose live findings only wait
// for the digest: an idle fail-closed webhook that refused nothing, or
// failures that are all digest findings. It was told once already, so a
// restart lists it with the lower-priority ones instead of announcing
// it again. A held page never is.
func (p Incident) DigestBound() bool {
	if len(p.Members) == 0 || p.Delivery.PageHeld() || p.criticalRoot() {
		return false
	}
	return idleWebhook(&p) || quietMembers(&p)
}
