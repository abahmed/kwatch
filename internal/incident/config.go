package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Config tunes the lifecycle. Zero values take the defaults.
type Config struct {
	// Settle is how long a new incident collects findings before its first
	// message. Page-tier incidents use PageSettle.
	Settle     time.Duration
	PageSettle time.Duration
	// BurstIncidents is how many incidents settling at once make a
	// burst. A burst takes Settle, not PageSettle, even at page tier: a
	// shared cause (a node pool, a registry) usually surfaces within it,
	// and one incident then replaces many.
	BurstIncidents int
	// ReviseSettle is how long a revised cause must hold before the
	// "cause revised" update is sent.
	ReviseSettle time.Duration
	// Hold is the base time a root must stay healthy before resolve; it
	// doubles for each recent recovery, up to MaxHold, which a page back
	// soon after a told resolve waits (a notification waits twice that,
	// at most ReopenWindow: returnHold).
	Hold    time.Duration
	MaxHold time.Duration
	// HeldMax bounds a resolve held because kwatch cannot observe the
	// incident's object. Past it the incident resolves as unconfirmed.
	HeldMax time.Duration
	// FlapCycles recoveries within FlapWindow make an incident flapping.
	FlapWindow time.Duration
	FlapCycles int
	// Remember is how long a resolved incident is kept for recurrence.
	Remember time.Duration
	// SeverityByReason and SeverityByOwnerKind override the derived tier.
	// Keys match case-insensitively; reasons win over owner kinds.
	SeverityByReason    map[string]string
	SeverityByOwnerKind map[string]string
	// Verifiable reports whether kwatch can currently observe a kind.
	// An incident whose root kind cannot be observed (missing permission,
	// API not served) is never resolved: the absence of findings there
	// is missing data, not recovery. Nil treats every kind as verifiable.
	Verifiable func(inventory.Kind) bool
	// VerifiableObject reports whether kwatch can observe one object. A
	// kind can be unverifiable as a whole while most of its objects are
	// still observed. Nil judges a root by its kind.
	VerifiableObject func(inventory.EntityID) bool
	// Watching reports whether a detector still waits out a bad state
	// of an object before raising it (a sustain counted from when
	// kwatch first saw it). A restored incident stays in the restore
	// grace while one of its former objects is watched. Nil watches
	// nothing.
	Watching func(inventory.EntityID) bool
	// AlertIdentity is a stable identity of this cluster (the
	// kube-system namespace UID). It is set only when no cluster name is
	// configured, and is hashed into the alert key of every new
	// incident, so two unnamed clusters paging one account never share
	// a key. Empty keeps the key of the root and mode alone.
	AlertIdentity string
	// NoFlapping turns flapping off: an incident that fails and recovers
	// again and again stays an ordinary open incident.
	NoFlapping bool
	// NoPaging turns paging rules off: no incident reaches the page
	// tier, so the loudest message is a notification.
	NoPaging bool
	// NonProduction marks a cluster that is not production: nothing in
	// it pages, so the loudest message is a notification, and the
	// reason says so (levelNonProd).
	NonProduction bool
	// NoReminders turns off the reminders an open incident repeats.
	NoReminders bool
	// NoHandover turns off the hand-over of a restored incident whose
	// failures another incident took over.
	NoHandover bool
	// NoJournalDetail keeps the journal to what every edition reads:
	// no break snapshots and no linked changes, which only Pro change
	// correlation and the dashboard show.
	NoJournalDetail bool
	// IDNonce is the nonce new incident IDs carry, 4 hex characters.
	// Empty draws a random one. Restore adopts the nonce of the newest
	// restored ID, so the nonce lives as long as the store's incidents:
	// a reset or a new volume starts with a new nonce, and its IDs never
	// equal earlier ones. Tests set it for deterministic IDs.
	IDNonce string
	// OwnNamespace is the namespace kwatch runs in, when known: its own
	// pods waiting for their volume right after it starts are expected
	// (own_start.go).
	OwnNamespace string
	// OwnWorkload is the name of kwatch's own Deployment, from its pod
	// name (OwnWorkloadOf). Empty turns the own-start quiet off: other
	// workloads of the namespace are never covered by it.
	OwnWorkload string
	// OldProblem is the horizon of an old problem: a low finding whose
	// onset is older than it when kwatch first sees it opens no
	// incident, and a problem that needs attention but had already
	// lasted that long when its incident opened is lowered to Low (see
	// old_problem.go). Zero turns both off.
	OldProblem time.Duration
}

// Defaults for Config counts; the durations are in timings.go.
const (
	DefaultBurstIncidents = 3
	DefaultFlapCycles     = 3
)

func (c Config) withDefaults() Config {
	set := func(v *time.Duration, d time.Duration) {
		if *v <= 0 {
			*v = d
		}
	}
	set(&c.Settle, DefaultSettle)
	set(&c.PageSettle, DefaultPageSettle)
	set(&c.ReviseSettle, DefaultReviseSettle)
	if c.BurstIncidents <= 0 {
		c.BurstIncidents = DefaultBurstIncidents
	}
	set(&c.Hold, DefaultHold)
	set(&c.MaxHold, DefaultMaxHold)
	set(&c.HeldMax, DefaultHeldMax)
	set(&c.FlapWindow, DefaultFlapWindow)
	set(&c.Remember, DefaultRemember)
	if c.FlapCycles <= 0 {
		c.FlapCycles = DefaultFlapCycles
	}
	return c
}

// hold returns the resolve hold for an incident with n recent recoveries.
func (c Config) hold(recentCycles int) time.Duration {
	hold := c.Hold
	for i := 0; i < recentCycles && hold < c.MaxHold; i++ {
		hold *= 2
	}
	return min(hold, c.MaxHold)
}

// holdFor is how long p must stay healthy before it resolves: the base
// hold doubled for each recent recovery, and multiplied by
// ChronicFactor when p is a chronic flapper, never beyond MaxHold. An
// incident that came back soon after a told resolve (returnedSoon)
// waits as a recurring incident (recurring.go) does: twice MaxHold, at
// most ReopenWindow. A digest-tier incident that opened twice within
// DigestChronicWindow waits MaxHold.
func (m *Manager) holdFor(p *Incident, now time.Time) time.Duration {
	if p.Delivery.recurring {
		return m.recurringHold()
	}
	hold := m.cfg.hold(len(recent(p.Cycles, now, m.cfg.FlapWindow)))
	if len(recent(p.Occurrences, now, ChronicWindow)) >= ChronicOccurrences {
		hold = min(hold*ChronicFactor, m.cfg.MaxHold)
	}
	if returnedSoon(p, now) {
		return m.returnHold(p)
	}
	if p.Tier == Digest &&
		len(recent(p.Occurrences, now, DigestChronicWindow)) >=
			ChronicOccurrences {
		hold = m.cfg.MaxHold
	}
	return hold
}

// returnedSoon reports an incident whose failure came back within
// ReopenWindow of a resolve people were told about, and is still coming
// back. A failure that returns every 45 minutes is never a flap
// (FlapWindow counts only quicker returns), and by the time a failure of
// 20 minutes recovers, its earlier opening has left ChronicWindow, so
// neither doubled its hold: each cycle said "healthy again" after 3 or 6
// minutes and "failing again" soon after. One return already proved a
// quiet spell of the usual length wrong, and a hold doubled for it (24
// minutes) is still shorter than the 25 to 40 minute gaps of such a
// failure, and so is MaxHold, so it waits as a recurring incident does
// (returnHold): a return inside that wait continues the incident, and
// the thread never hears "healthy again" just before it fails. Its last
// return (lastReturn) must be within ReopenWindow of when this recovery
// began, so a failure that came back once and then stayed down for a day
// recovers with the usual hold.
// An occurrence nobody heard of or of another mode does not count. It
// reads only what a restart keeps (History, Opened, Cycles,
// RecoveringSince).
func returnedSoon(p *Incident, now time.Time) bool {
	if !p.RecoveringSince.IsZero() {
		now = p.RecoveringSince
	}
	if len(p.History) == 0 || now.Sub(lastReturn(p)) > ReopenWindow {
		return false
	}
	o := p.History[len(p.History)-1]
	return o.Heard && !o.Resolved.IsZero() &&
		p.Opened.Sub(o.Resolved) <= ReopenWindow && sameFailure(p, o)
}

// flaps reports whether cycles recoveries make an incident flapping.
func (m *Manager) flaps(cycles int) bool {
	return !m.cfg.NoFlapping && cycles >= m.cfg.FlapCycles
}
