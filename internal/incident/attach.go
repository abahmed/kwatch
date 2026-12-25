package incident

import (
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// selfRow names the explain row of a workload blamed for itself.
const selfRow = explain.RuleSelf

// Standalone reports an incident that nothing ties to another failure:
// no cause was found, or the workload is blamed for itself. Many of them
// in one namespace at one time are a namespace outage.
func (p *Incident) Standalone() bool {
	return p.Cause == nil || p.Cause.Rule == selfRow
}

// placement is where the findings of one failure belong: the root of
// their incident, the cause that explains them and what kwatch could
// not check on the way.
type placement struct {
	root       inventory.EntityID
	cause      *rootcause.CauseRecord
	unverified []string
	// held is the cause kwatch held back for a kind it cannot read,
	// when it grouped the failure; see heldCause.
	held *heldCause
	// checked lists the kinds upstream of the failure that were found
	// healthy and unchanged; see Incident.Checked.
	checked []string
	// considered lists the other causes above the floor, best first,
	// as "root (row, confidence)"; see Incident.Considered.
	considered []string
	// unclear is set, with no cause, when candidates outside root's
	// own workload were considered and dropped.
	unclear bool
	// holdRestored reports that the incident is a restored one still in
	// the restore grace: its model is rebuilt without the events and
	// logs behind a cause, so a cause it cannot confirm yet stays. It
	// looks at every member, and is asked for each finding attached, so
	// only what needs the answer calls it. Nil says no.
	holdRestored func() bool
	// outscored lists the roots of the alternatives that explain the
	// failures through the same row as cause and score at least as high.
	outscored []inventory.EntityID
	// proCause is set when a Pro analysis the edition withholds (a
	// shared factor) would have explained the failure.
	proCause bool
	// toldGone is set when the root of the cause told was seen failing
	// and no longer does (cause_sticky.go).
	toldGone bool
}

// placeArea moves the findings of every failure of a solved area to
// the incident of the cause that covers it. A storm puts a thousand
// failures under one cause, so the cause covering each failure and the
// record of each cause are looked up once per area, not per failure.
func (m *Manager) placeArea(
	s explain.Snapshot, area explain.Area, placed map[detection.Key]bool,
) {
	p := newAreaPlacer(s, area)
	refuted := ownChangeSolves{}
	for _, failure := range area.Failures {
		where := p.placementOf(failure)
		for _, f := range s.Findings[failure] {
			f = handlerLeftover(s, f, where)
			if f.Advisory {
				// A configuration risk follows no cause; it joins the
				// incident rooted at its own object (adoptAdvisories).
				continue
			}
			m.attach(s.Now, f, where)
			placed[f.Key()] = true
			refuted.note(where)
		}
	}
	m.dropRefutedChanges(s.Now, area.ChangeRefuted, refuted, placed)
}

// attach makes s a member of the incident of where.root. A finding that
// belonged to another incident is moved: its cause was revised.
func (m *Manager) attach(
	now time.Time, s detection.Finding, where placement,
) {
	if s.Advisory && !m.hasFailure(where.root) {
		// A configuration risk is not an incident. It joins the
		// incident of a real failure of the same root, if there is one.
		return
	}
	if m.nodeRemoved(s.Entity) {
		return // a deleted node cannot fail (node_removed.go)
	}
	s, where = m.joinStuckPeers(s, where)
	where = m.joinLeftover(s, where)
	where = m.keepOwnRoot(s, where)
	if m.heldForChurn(now, s, where) || m.leavesAsHistory(now, s, where) ||
		m.agesOut(now, s, where) || m.heldOnYoungNode(now, s, where) {
		return
	}
	s = withNodeAge(m.model, s)
	key := s.Key()
	where = m.reroute(now, s, where)
	revised, rerooted := false, false
	if previous, ok := m.heldBy(now, s, where); ok &&
		!m.holds(previous, where.root) {
		if m.keepsMember(now, previous, s, where) {
			return
		}
		revised = true
		rerooted = m.revise(now, s, previous, where.root)
	}
	p := m.incident(now, where.root, s)
	m.inheritPage(now, p, s)
	if revised && !rerooted {
		p.note(now, "cause revised: now explained by "+describe(where.root))
	}
	p.startOver(now, s)
	m.noteJoining(now, p, s)
	m.noteRose(p, s)
	p.Members[key] = s
	p.rejoined = p.rejoined || (p.restored && !s.Advisory)
	logMember("added to", p, key)
	p.unsupersede(now, whyUnsupersedeRejoined)
	where = m.keepToldCause(now, p, s.Entity,
		m.withoutOwnPartCause(p, s.Entity, where))
	p.takeCause(now, m.holdingRestored(now, p, where))
	p.Unverified = rootcause.MergeUnverified(p.Unverified, where.unverified)
	p.noteChecked(where)
	m.byMember[key] = p.ID
	m.changed[p.ID] = true
	m.releaseYoungFor(now, where.root)
}

// noteChecked keeps what the reasoning behind where looked at.
func (inc *Incident) noteChecked(where placement) {
	for _, kind := range where.checked {
		inc.Checked = mergeSorted(inc.Checked, kind)
	}
	if len(where.considered) > 0 {
		inc.Considered = where.considered
	}
}

// holdingRestored marks where as one for a restored incident p in the
// restore grace (placement.holdRestored).
func (m *Manager) holdingRestored(
	now time.Time, p *Incident, where placement,
) placement {
	where.holdRestored = func() bool { return m.inGrace(p, now) }
	return where
}

// keepsMember keeps finding s in its incident, and says so, when moving
// it would only be noise. What people were told about long ago was not
// caused by something that began this morning: the new cause explains
// only the new failures. And the same failures blamed on another object
// of the same workload are not news either: the root stays as announced.
// A failure whose evidence merely aged out is not a new problem while
// the incident's root still fails.
func (m *Manager) keepsMember(
	now time.Time, previous string, s detection.Finding, where placement,
) bool {
	key := s.Key()
	if !m.staysInGroup(previous, where) &&
		!m.onlyRepeatsScheduler(previous, where) &&
		!m.edgesOutIncumbent(now, previous, where) &&
		!m.beganTooLate(previous, where.cause) &&
		!m.sameChainFlip(previous, key, where.root) &&
		!m.lapsedOutsideGroup(previous, s, where) &&
		!m.deletionFinishing(previous, s, where) &&
		!m.releaseStays(previous, s, where) &&
		!m.blamesFellowVictim(previous, s, where) &&
		!m.swingsBack(now, key, where.root) &&
		!m.keepsRejoined(now, previous, s, where) {
		return false
	}
	m.noteRose(m.incidents[previous], s)
	m.incidents[previous].Members[key] = s
	// The kept finding may have changed (worse, another mode): the
	// incident's mode, impact, tier and stage follow it (refresh).
	m.changed[previous] = true
	return true
}

// ratchetTier keeps an announced incident at the loudest tier it reached.
// Members of a crash loop come and go within seconds, and a tier that
// followed them would flip between page and notify, each flip a
// "material change". Escalation is news; de-escalation is told by the
// recovery. Before the first message the tier still follows the members,
// and so does the provisional tier of a restored incident
// (restore_reasons.go).
//
// Where nothing pages (paging off, or a cluster set as not production)
// the kept tier is capped like the computed one: a page restored from
// before the setting falls to a notification without a message. Its
// alert stays open at the pagers (Delivery) until its resolve closes
// it.
func (m *Manager) ratchetTier(
	p *Incident, computed Tier, now time.Time,
) Tier {
	tier := m.keptTier(p, computed, now)
	if tier > Notify && (m.override.noPage || m.override.nonProd) {
		return Notify
	}
	return tier
}

// keptTier is the ratchet itself, before the cap of ratchetTier.
func (m *Manager) keptTier(
	p *Incident, computed Tier, now time.Time,
) Tier {
	if m.provisional(p, now) && !unpaged(p) {
		return m.provisionalTier(p, computed)
	}
	if p.Announced.IsZero() || computed >= p.Tier || unpaged(p) {
		return computed
	}
	return p.Tier
}

// refresh recomputes what depends on the whole member set of every
// incident that changed in this Apply: mode, impact and tier. Doing it
// once per incident keeps a storm of members linear.
func (m *Manager) refresh(model inventory.Reader, now time.Time) {
	for id := range m.changed {
		if p := m.incidents[id]; p != nil {
			p.Mode = incidentMode(p)
			p.Impact = impact(model, p)
			p.own = ownFactsOf(model, p)
			p.Serving = stillServing(model, p)
			p.Belongs = belongsOf(model, p)
			p.noteServing(model, now)
			p.PreviousServes = previousServes(model, p)
			p.admissionBlocked = admissionBlocked(model, p)
			p.noteRejection(now)
			p.routedMissing = routedMissing(model, p)
			p.RootMissing = leftoverRootGone(model, p)
			p.impactPeak = max(p.impactPeak, impactSize(p))
			p.noteRadius(model)
			p.rememberRootReasons()
			p.noteStage()
			p.noteModes()
			p.notePodPeak()
			p.causeChain = m.inChain(p)
			was := p.Tier
			m.noteChronic(p)
			base, why := tierWhy(p)
			computed := m.override.apply(p, base)
			p.Tier = m.ratchetTier(p, computed, now)
			p.noteLevel(m.levelFor(p, base, why, computed))
			p.Tier = m.ownStartTier(p, p.Tier, now)
			m.tierChanged(p, was, now, "members")
			m.observe(p, now)
			m.noteProblem(p, now)
		}
	}
	clear(m.changed)
}

// wasAnnounced reports whether people were told about p and it is not
// closed yet.
func wasAnnounced(p *Incident) bool {
	switch p.State {
	case Open, Recovering, Flapping:
		return true
	}
	return false
}

// detach removes finding s from its incident and notes the recovery.
// stillFailing says the object has another active failure: a restored
// incident whose detector words the failure differently once every
// source is listed ("has not succeeded since" becomes "the last runs
// failed") recovered nothing, so inside the restore grace the swap is
// not noted as a recovery.
func (m *Manager) detach(
	now time.Time, s detection.Finding, stillFailing bool,
) {
	key := s.Key()
	m.forgetAged(key)
	delete(m.churn.held, key)
	delete(m.churn.young, key)
	delete(m.left, key)
	delete(m.flips, key)
	id, ok := m.byMember[key]
	if !ok {
		return
	}
	delete(m.byMember, key)
	p := m.incidents[id]
	if p == nil {
		return
	}
	delete(p.Members, key)
	// What is left decides the tier and the page rules now (refresh).
	m.changed[p.ID] = true
	logMember("removed from", p, key)
	m.noteLeaving(p, s, stillFailing)
	if stillFailing {
		m.noteReworded(now, p, s)
	}
	m.noteGraceLeft(p, now, stillFailing)
	if !(stillFailing && m.tierUnsettled(p, now)) {
		about := s.Entity
		p.noteAbout(now,
			RecoveredPrefix+s.Summary+" ("+describe(s.Entity)+")", &about)
		p.Timeline[len(p.Timeline)-1].StillFailing = stillFailing ||
			m.podStillDown(s.Entity)
	}
	if !s.Advisory && !hasFailingMember(p) {
		m.dropAdvisories(p)
	}
}

// noteJoining notes s joining p on the timeline, unless it is a member
// already or one restored incident p was saved with.
func (m *Manager) noteJoining(now time.Time, p *Incident, s detection.Finding) {
	if _, known := p.Members[s.Key()]; known || rejoined(p, s) ||
		m.quietAdvisory(now, p, s) {
		return
	}
	about := s.Entity
	p.noteAbout(now, memberNote(s), &about)
}

// hasFailure reports whether root has a live incident with a real
// failure among its members.
func (m *Manager) hasFailure(root inventory.EntityID) bool {
	p := m.lookup(root)
	return p != nil && p.State != Resolved && hasFailingMember(p)
}

// hasFailingMember reports whether any member of p is a failure rather
// than a configuration risk.
func hasFailingMember(p *Incident) bool {
	for _, s := range p.Members {
		if !s.Advisory {
			return true
		}
	}
	return false
}

// dropAdvisories removes the configuration risks from an incident whose
// last failure recovered, so the incident recovers too. The risks stay
// active findings and join the next failure of the same root.
func (m *Manager) dropAdvisories(p *Incident) {
	for key, s := range p.Members {
		if s.Advisory {
			delete(p.Members, key)
			delete(m.byMember, key)
		}
	}
	m.changed[p.ID] = true
}

// logMember writes a debug line when a finding joins or leaves an incident.
// It is off by default; -v=4 shows which member keeps an incident open.
func logMember(change string, p *Incident, key detection.Key) {
	klog.V(4).InfoS("incident: finding "+change+" incident",
		"component", "incident", "incident", p.ID, "root", p.Root.String(),
		"entity", key.Entity.String(), "reason", key.Reason,
		"members", len(p.Members), "state", p.State.String())
}

// leavesAsHistory takes an eviction that is over out of its incident and
// reports whether it did.
func (m *Manager) leavesAsHistory(
	now time.Time, s detection.Finding, where placement,
) bool {
	if !m.outlivedEviction(s, where) {
		return false
	}
	m.leaveHistory(now, s)
	return true
}

// reroute sends a failure back to the incident whose story it belongs to:
// one that took over from its root, one it moved away from, the node
// outage it was suspected of, the node outage whose place it names, or
// the outage its node joined.
func (m *Manager) reroute(
	now time.Time, s detection.Finding, where placement,
) placement {
	where = m.joinScaledWorkload(s, where)
	where = m.retakeSuperseded(now, s, where)
	where = m.retakeFormer(now, s, where)
	where = m.retakeSuspect(now, s, where)
	where = m.retakeReworded(now, s, where)
	where = m.retakeZone(now, where)
	return m.joinOutages(now, s, where)
}
