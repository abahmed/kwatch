package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Record is the persisted form of an incident. Members are not stored: they
// are re-derived from the cluster after a restart and re-attach to the
// incident of their root, so nothing is announced twice. ID and Root are
// independent: the ID is opaque and Root is the current root.
type Record struct {
	ID              string
	Root            inventory.EntityID
	Previous        string                 `json:",omitempty"`
	Cause           *rootcause.CauseRecord `json:",omitempty"`
	Tier            Tier
	State           State
	Opened          time.Time
	Announced       time.Time
	RecoveringSince time.Time
	Resolved        time.Time
	// HeldSince was added with the bounded hold for missing data.
	HeldSince   time.Time `json:",omitempty"`
	Cycles      []time.Time
	Occurrences []time.Time `json:",omitempty"`
	Revision    int
	Digest      string
	Timeline    []Event
	// Scope, Held and SupersededBy were added after the first format;
	// records without them restore as described in Restore.
	Scope        Scope  `json:",omitempty"`
	Held         bool   `json:",omitempty"`
	SupersededBy string `json:",omitempty"`
	// Unverified and CauseUnclear were added later; older records
	// restore without them and the next explanation fills them again.
	Unverified   []string `json:",omitempty"`
	CauseUnclear bool     `json:",omitempty"`
	// Checked came with the "checked and found healthy" wording; older
	// records restore without it and the next explanation fills it.
	Checked []string `json:",omitempty"`
	// Considered came with the audit alternatives; older records lack it.
	Considered []string `json:",omitempty"`
	// Reminded was added with the weekly reminder; an older record
	// restores as never reminded, which costs at most one reminder.
	Reminded time.Time `json:",omitempty"`
	// Reminders was added with the reminder back-off; an older record
	// restores as zero, the normal first interval.
	Reminders int `json:",omitempty"`
	// Mode, Fix and History were added for recurrence memory; older
	// records restore without them.
	Mode detection.Mode `json:",omitempty"`
	Fix  Fix            `json:",omitempty"`
	// Recovery was added with the "resolved after" memory and the fix
	// confirmation; older records restore without it.
	Recovery Recovery     `json:",omitzero"`
	History  []Occurrence `json:",omitempty"`
	// ImpactPeak, Revised and RevisedAt were added so a restart neither
	// re-reports impact that already peaked nor drops a pending "cause
	// revised" update. Older records restore without them: the peak is
	// rebuilt from the current impact and no revision is pending.
	ImpactPeak int       `json:",omitempty"`
	Revised    bool      `json:",omitempty"`
	RevisedAt  time.Time `json:",omitempty"`
	// Replaced says the revision swapped a known cause for another.
	Replaced bool `json:",omitempty"`
	// RootReasons are the root's own reasons seen so far, so a restart
	// does not re-report a condition the incident already covered. Older
	// records restore without them and rebuild the set from the members.
	RootReasons []string `json:",omitempty"`
	// RestatedReasons are the RootReasons that only restated the
	// incident when first seen (fingerprint.go restatedOnce). Older
	// records restore without them: those reasons count, as before.
	RestatedReasons []string `json:",omitempty"`
	// AlertKey was added so paging alerts keep their identity across
	// restarts. An older announced record restores with the key derived
	// from its root and mode, as a new announcement would get it.
	AlertKey string `json:",omitempty"`
	// Paged, PagedKnown, DigestedAt, RolledUp, PodPeak and PageHeld
	// were added with paging-only resolves, chronic reminders and
	// repeated-page suppression. A record without PagedKnown restores an
	// announced incident as paged, which keeps the old behaviour: its
	// resolve reaches every provider.
	Paged      bool      `json:",omitempty"`
	PagedKnown bool      `json:",omitempty"`
	DigestedAt time.Time `json:",omitempty"`
	RolledUp   bool      `json:",omitempty"`
	PodPeak    int       `json:",omitempty"`
	PageHeld   bool      `json:",omitempty"`
	// FlapPaged was added so the one update that tells the pagers a held
	// page keeps coming back stays once per incident across a restart.
	// Older records restore without it.
	FlapPaged bool `json:",omitempty"`
	// Recurring and RecurringSaid were added with the quiet returns of
	// an incident that keeps coming back; older records restore
	// without them and the next return that counts sets them.
	Recurring     bool `json:",omitempty"`
	RecurringSaid bool `json:",omitempty"`
	// Modes are every failure mode the incident's members had, so a
	// restart does not make the same failure of a root look new. Older
	// records restore without them.
	Modes []detection.Mode `json:",omitempty"`
	// ReopenedAt was added with true re-opens: a restart keeps a pending
	// "failing again" update. Older records restore without it.
	ReopenedAt time.Time `json:",omitempty"`
	// ReopenedFrom is the root of the incident a failure that never
	// stopped left, for the owed "failing again" update (reclaim.go).
	// Older records restore without it, as a plain return.
	ReopenedFrom inventory.EntityID `json:",omitempty"`
	// RepeatCount was added with typed repeat counts; older records
	// restore with zero and the next reopen sets it.
	RepeatCount int `json:",omitempty"`
	// Unheard marks an announced incident that no message ever reached
	// (held, then resolved, or out of scope). It is the inverse of what
	// is kept in memory, so older records restore as heard, except a
	// held one: ToldKnown is written by every record that has Unheard,
	// and a held record without it was saved before Unheard existed, when
	// a held announcement was never told.
	Unheard   bool `json:",omitempty"`
	ToldKnown bool `json:",omitempty"`
	// StagePeak and AnnouncedRoute were added with the restart review.
	// StagePeak keeps a crash loop that began after the announcement
	// from reading as news again after a restart; AnnouncedRoute is how
	// the first announcement was routed, which the resolve reuses. Older
	// records restore without them.
	StagePeak      uint8           `json:",omitempty"`
	AnnouncedRoute *AnnouncedRoute `json:",omitempty"`
	// Subject is what the first message was about. Older records restore
	// without it and their resolve names the root.
	Subject inventory.EntityID `json:",omitempty"`
	// Ack is the acknowledgement the thread was told about; AckIgnored
	// are the objects whose annotation predates it, AckAll that there
	// were too many to list and all of them do (ack_stale.go).
	Ack        *Ack                 `json:",omitempty"`
	AckIgnored []inventory.EntityID `json:",omitempty"`
	AckAll     bool                 `json:",omitempty"`
	// Demoted was added with lowering the tier of an announced incident.
	Demoted bool `json:",omitempty"`
	// HeldUpdate marks a material-change update that was waiting for its
	// investigation when the record was saved. Digest then holds the
	// fingerprint before that update, and the restore does not adopt the
	// current one, so the update is decided again.
	HeldUpdate bool `json:",omitempty"`
	// FormerRoot and RerootedAt remember the root a cause revision moved
	// the incident away from, so a restart does not make the failure
	// that goes back there look new; PastRoots are every root it left.
	// Older records restore without them (FormerRoot alone, or none).
	FormerRoot inventory.EntityID   `json:",omitempty"`
	RerootedAt time.Time            `json:",omitempty"`
	PastRoots  []inventory.EntityID `json:",omitempty"`
	// RejectionSeenAt is when a request was last seen refused because of
	// the incident's webhooks. Older records restore without it, as
	// never having seen one.
	RejectionSeenAt time.Time `json:",omitempty"`
	// Merged are the roots of the node outage this incident speaks for,
	// so a restart keeps their failures in it.
	Merged []inventory.EntityID `json:",omitempty"`
	// Facts are captured log lines and investigation output, already
	// redacted, that the detail page quotes. Bounded in size and count.
	Facts []string `json:",omitempty"`
	// Alerts and FromAlert are the Alertmanager alerts attached to the
	// incident; older records restore without them.
	Alerts    []AlertEvidence `json:",omitempty"`
	FromAlert bool            `json:",omitempty"`
	// Headline and DocsLink are what the dashboard detail page shows;
	// older records have neither and restore without them.
	Headline string `json:",omitempty"`
	DocsLink string `json:",omitempty"`
	Likely   string `json:",omitempty"`
	// Problem is the incident's stable problem title; older records
	// restore without it and get one when their findings are back.
	Problem     string `json:",omitempty"`
	ProblemFull string `json:",omitempty"`
	// TitledFor are the failing members Problem was written for,
	// bounded like Members (problem_members.go). Older records restore
	// without them and take their members as the baseline.
	TitledFor []detection.Key `json:",omitempty"`
	// TitleSubject is the object Problem leads with. Older records
	// restore without it and are checked by their title's words.
	TitleSubject inventory.EntityID `json:",omitzero"`
	// Steps are the suggested steps of the last message; older records
	// restore without them.
	Steps []FixStep `json:",omitempty"`
	Said  Account   `json:",omitzero"`
	// Reasons are the reasons of the failing members when the record
	// was saved. Until all of them are seen again after a restart, the
	// incident's tier is provisional (see provisional). Older records
	// restore with RootReasons in their place.
	Reasons []string `json:",omitempty"`
	// Members are the entities of the failing members when the record
	// was saved, bounded by maxSavedMembers. A restored incident whose
	// members do not come back is handed over to the incident that holds
	// any of them (handover.go), even when its root no longer exists.
	// Older records restore without them.
	Members []inventory.EntityID `json:",omitempty"`
	// MemberKeys are the object and reason of each failing member when
	// the record was saved, bounded like Members (rejoined). Older
	// records restore without them (formerKeys).
	MemberKeys []detection.Key `json:",omitempty"`
	// AdvisoryKeys are the risks (Advisory members) the record was
	// saved with, bounded like Members (restore_advisory.go). Older
	// records restore without them.
	AdvisoryKeys []detection.Key `json:",omitempty"`
	// Breaks, LinkedChanges, Transitions, ErrorKey and Level are the
	// incident's journal (journal.go), each bounded. Older records
	// restore without them: the journal starts at the restart.
	Breaks        []BreakSnapshot    `json:",omitempty"`
	LinkedChanges []inventory.Change `json:",omitempty"`
	Transitions   []Transition       `json:",omitempty"`
	ErrorKey      string             `json:",omitempty"`
	Level         string             `json:",omitempty"`
	// Widest is the journal's widest radius (radius.go).
	Widest Radius `json:",omitzero"`
	// MovedInto and MovedFrom are Incident.Moved; older records restore
	// without links.
	MovedInto string   `json:",omitempty"`
	MovedFrom []string `json:",omitempty"`
	// ToldCauses (hashes), ToldCause and ToldCauseKnown are the causes
	// told (cause_told.go). An older record restores without them and
	// adopts the cause it has as told.
	ToldCauses     []string `json:",omitempty"`
	ToldCause      string   `json:",omitempty"`
	ToldCauseKnown bool     `json:",omitempty"`
	// Attempt and AttemptLate are the fix attempt told and whether its
	// "still failing" update was decided (fix_attempt.go), so a restart
	// inside FixWatch still sends it. Older records restore without
	// them, as before: no attempt is watched.
	Attempt     *inventory.Change `json:",omitempty"`
	AttemptLate bool              `json:",omitempty"`
	// SequenceMark is the ID sequence's high-water mark (id_sequence.go).
	SequenceMark
	Marks
}

// Restore loads records after a restart. Until graceUntil, restored open
// incidents without members are not moved to recovering: detectors need
// time to re-raise their findings after the model is rebuilt. Without a
// live record there is nothing to wait for, and no grace applies. New IDs
// continue after the highest sequence number ever used (id_sequence.go).
func (m *Manager) Restore(records []Record, graceUntil time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range records {
		p := restored(r)
		p.causes = causeMemory{told: r.ToldCauses, last: r.ToldCause,
			known: r.ToldCauseKnown}
		if p.State != Resolved {
			// Only restored live incidents wait for their findings;
			// with none, such as on a cold start, new incidents
			// recover as usual.
			m.restoreGrace = graceUntil
		}
		m.incidents[p.ID] = p
		m.indexRestored(p)
		m.restoreFormer(p)
		m.churn.knowNode(p.Root)
		m.restoreGroup(p)
		m.indexFormer(p)
		m.indexRejoin(p)
		m.indexAdvisories(p.ID, r.AdvisoryKeys)
		if wasAnnounced(p) && !r.HeldUpdate {
			m.rememberTold(p)
			m.refingerprint = append(m.refingerprint, p.ID)
		}
	}
	m.restoreSequence(records)
	m.indexResolvedRestored()
}

// restoreSets rebuilds the failure modes, the root's own reasons and
// the moved links.
func restoreSets(p *Incident, r Record) {
	p.heldSince, p.ackIgnored = r.HeldSince, r.AckIgnored
	p.ackAll, p.marks.Reported = r.AckAll, 0
	p.Moved = Moved{Into: r.MovedInto, From: r.MovedFrom}
	p.Pending.titledFor = restoredTitleSet(r)
	p.titleSubject = r.TitleSubject
	for _, mode := range r.Modes {
		if p.modes == nil {
			p.modes = map[detection.Mode]struct{}{}
		}
		p.modes[mode] = struct{}{}
	}
	for _, reason := range r.RootReasons {
		if p.rootReasons == nil {
			p.rootReasons = map[string]bool{}
		}
		p.rootReasons[reason] = false
	}
	for _, reason := range r.RestatedReasons {
		if _, ok := p.rootReasons[reason]; ok {
			p.rootReasons[reason] = true
		}
	}
}

// savedDigest is the fingerprint to persist: the one before a held update
// is the one people were last told about.
func (p Incident) savedDigest() string {
	if p.updateHeld {
		return p.prevDigest
	}
	return p.Digest
}

// heard reports whether anyone was told of the incident before the
// restart. A held record from before ToldKnown existed was never told.
func (r Record) heard() bool {
	if r.Held && !r.ToldKnown {
		return false
	}
	return !r.Unheard
}

// restored rebuilds an incident from its record.
//
// A held announcement never reached delivery, so it restores as settling
// and is announced again. A record from before scope was persisted that
// was announced is treated as delivered, so its resolve is not dropped.
func restored(r Record) *Incident {
	p := &Incident{
		ID: r.ID, Root: r.Root, Previous: r.Previous,
		Cause: restoredCause(r.Cause),
		Tier:  r.Tier, State: r.State, Opened: r.Opened,
		Announced: r.Announced, RecoveringSince: r.RecoveringSince,
		Resolved: r.Resolved, Cycles: r.Cycles, Occurrences: r.Occurrences,
		Revision: r.Revision, Digest: r.Digest, Timeline: r.Timeline,
		Scope: r.Scope, SupersededBy: r.SupersededBy,
		Unverified: r.Unverified, CauseUnclear: r.CauseUnclear,
		Checked: r.Checked, Considered: r.Considered, Reminded: r.Reminded,
		Reminders: r.Reminders, marks: r.Marks, pastRoots: r.PastRoots,
		Mode: r.Mode, Fix: r.Fix, History: r.History, Recovery: r.Recovery,
		Members:    make(map[detection.Key]detection.Finding),
		impactPeak: r.ImpactPeak, AlertKey: r.AlertKey,
		sent: restoredSent(r), restored: true,
		DigestedAt: r.DigestedAt, RepeatCount: r.RepeatCount,
		stagePeak: stage(r.StagePeak), AnnouncedRoute: r.AnnouncedRoute,
		Ack: r.Ack, Subject: r.Subject, formerRoot: r.FormerRoot,
		rerootedAt: r.RerootedAt, rejectionAt: r.RejectionSeenAt,
		rejectionSeen: !r.RejectionSeenAt.IsZero(), Merged: r.Merged,
		Facts: r.Facts, Headline: r.Headline, DocsLink: r.DocsLink, Likely: r.Likely,
		Alerts: r.Alerts, FromAlert: r.FromAlert,
		Problem: r.Problem, ProblemFull: r.ProblemFull, Steps: r.Steps, Said: r.Said,
		Attempt: r.Attempt, attemptLate: r.AttemptLate,
		Delivery: Delivery{
			paged: r.Paged, rolledUp: r.RolledUp,
			podPeak: r.PodPeak, pageHeld: r.PageHeld,
			demoted: r.Demoted, flapPaged: r.FlapPaged,
			recurring: r.Recurring, recurringSaid: r.RecurringSaid,
		},
		Pending: Pending{
			reopenedAt: r.ReopenedAt, leftFrom: r.ReopenedFrom,
			revised:   r.Revised,
			revisedAt: r.RevisedAt, replaced: r.Replaced,
		},
	}
	restoreSets(p, r)
	p.awaited = awaitedReasons(r)
	p.formerMembers, p.formerKeys = r.Members, formerKeys(r)
	p.formerAdvisories = r.AdvisoryKeys
	restoreDefaults(p, r)
	restoreTiers(p, r)
	restoreJournal(p, r)
	return p
}

// restoreDefaults fills what an older record left out and undoes what
// never reached delivery: a held announcement restores as settling.
func restoreDefaults(p *Incident, r Record) {
	if !r.PagedKnown && wasAnnounced(p) {
		p.Delivery.MarkPaged()
	}
	if p.AlertKey == "" && wasAnnounced(p) {
		p.AlertKey = alertKey(p.Root, p.Mode)
	}
	if r.Held {
		p.State, p.Announced, p.Digest = Settling, time.Time{}, ""
		p.Scope = ScopeUnknown
	}
	if p.Scope == ScopeUnknown && wasAnnounced(p) {
		p.Scope = ScopeIn
	}
}

// restoreTiers keeps the saved tier as the one of the record and, for an
// announced incident, as the one people last heard, so a rise after the
// restart is still told as one (TierRaised).
func restoreTiers(p *Incident, r Record) {
	p.restoredTier = r.Tier
	if r.heard() && wasAnnounced(p) {
		p.Delivery.sentTier, p.Delivery.sentKnown = r.Tier, true
	}
}
