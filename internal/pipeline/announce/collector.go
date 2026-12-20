package announce

import (
	"context"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
)

// Env is everything a Collector needs from the pipeline.
type Env struct {
	Incidents *incident.Manager
	Messages  compose.Writer
	// History is the model's change record; nil without a model.
	History inventory.HistoryReader
	// Scope reports whether people want to hear about an incident; nil
	// keeps every incident.
	Scope func(incident.Incident) bool
	// Sink receives every message with its decision.
	Sink func(context.Context, incident.Decision, notification.Message)
	// Write writes the message for a decision as of a time.
	Write func(incident.Decision, time.Time) notification.Message
	// WithChanges adds the latest changes to a decision of an incident
	// without a cause.
	WithChanges func(incident.Decision, time.Time) incident.Decision
	// KindNames is the API's spelling of the custom kinds a message
	// about an incident may name; nil or empty when none is known.
	// Optional.
	KindNames func(incident.Incident) map[inventory.Kind]string
	// SaveStartup hands the startup marker to the incident writer.
	SaveStartup func(StartupState)
	// Withheld counts the Pro findings a Community edition did not
	// show; the startup sends their count when Messages.ProNote is set.
	// Optional.
	Withheld func(time.Time) feature.WithheldCounts
	// WithheldToday counts the Pro findings first withheld on the UTC
	// day of a time, for the daily Pro checks note. Optional.
	WithheldToday func(time.Time) feature.WithheldCounts
	// OwnNamespace is the namespace kwatch runs in, when known: its own
	// risks are left out of the digest.
	OwnNamespace string
	// Restart is how this start followed the previous session, for the
	// audit of a quiet restart (restart_message.go). Optional.
	Restart Restart
	// Notify sends the gap message with a report: the startup sentence,
	// the gap and what changed meanwhile (see HoldGap). Optional.
	Notify func(report string)
}

// Collector holds the state of the collecting steps. Its exported
// fields are that state, readable by the pipeline's tests.
type Collector struct {
	env Env
	// Startup is the cold-start summary state.
	Startup Startup
	// Low collects the digest-tier decisions of the current window.
	Low LowDigest
	// Outages holds each namespace's announcements while an outage opens.
	Outages map[string]*OutageHold
	// outages remembers the last outage message of each namespace (see
	// outage_recent.go).
	outages map[string]*outageMemo

	// advisories lists the active advisory findings; nil when the
	// engine has none to offer. The digest names only the ones that
	// are happening now (see PendingRisks), each once.
	advisories func() []detection.Finding
	// digested are the incidents a digest listed that have not spoken
	// since (see DigestState.Listed).
	digested []string
	// mentionedRisks are the findings a digest already named, by
	// riskKey; persisted with the digest state (DigestState.Risks).
	mentionedRisks map[string]bool
	// ongoingMarks is how often each listed problem had been seen when
	// a digest last listed it, by incident ID; ongoingChecked is when
	// the open ones were last compared with it.
	ongoingMarks   map[string]int
	ongoingChecked time.Time
	// ongoingShown is how each ongoing problem was last listed in full
	// (see ongoing_compact.go), by incident ID.
	ongoingShown map[string]shown
	// failingShown is when each notification was last listed as still
	// failing, failingWoke when the collector last opened a window for
	// such lines, failingChecked when it last looked and failingNext
	// when it may open the next (ongoing_failing.go).
	failingShown                             map[string]time.Time
	failingWoke, failingChecked, failingNext time.Time
	// seenAt is when the collector first ran; wakeDone is the start of
	// the last wake-up summarised and wake the summary the next digest
	// carries (see noteWake).
	seenAt, wakeDone time.Time
	wake             *compose.WakeLine
	// plannedDone is the start of the last scheduled operation a
	// digest line was kept for (see notePlanned).
	plannedDone time.Time
	// restoredSince is the saved start of the digest window of the
	// previous run, kept until the first entry of this run's window
	// (see windowStart).
	restoredSince time.Time
	// restoredListed are the incidents the early restored summary named
	// (see ListRestored).
	restoredListed map[string]bool
	// restoredCounted are the restored incidents it only counted as
	// unchanged: they are not named, so they owe no introduction.
	restoredCounted map[string]bool
	// restoredIntros are the restored incidents still owed their
	// introduction, and introsNoted says they were collected this
	// start (restored_intro.go).
	restoredIntros []incident.Incident
	introsNoted    bool
	// gap is the gap report held for the restart message (HoldGap).
	gap string
	// folded are the restored incidents whose first demotion to the
	// digest tier was folded into a digest, not posted (see
	// carriesThread).
	folded map[string]bool
	// readiness is the daily upgrade-readiness line of the digest.
	readiness readinessItem
	// proChecks is the last Pro checks note (see pro_checks.go).
	proChecks proChecks
}

// New returns a Collector over env.
func New(env Env) *Collector {
	return &Collector{
		env:            env,
		Outages:        map[string]*OutageHold{},
		mentionedRisks: map[string]bool{},
		ongoingMarks:   map[string]int{},
		folded:         map[string]bool{},
	}
}

// SetAdvisories sets the source of the active advisory findings.
func (c *Collector) SetAdvisories(f func() []detection.Finding) {
	c.advisories = f
}

// NoteDecisions asks the next close check to run when a resolve is among
// decisions, since only a resolve can finish a listing.
func (c *Collector) NoteDecisions(decisions []incident.Decision) {
	for _, d := range decisions {
		if d.Action == incident.Resolve {
			c.Startup.CheckSummary = true
			return
		}
	}
}

// NoteQuietResolves handles the incidents that resolved without a
// decision (a quiet supersede): that is a resolve, so the listings are
// checked, and every announcement still held for them is dropped. They
// told no story of their own, and delivering one later would open a
// thread nobody would ever close.
func (c *Collector) NoteQuietResolves(ids []string) {
	if len(ids) == 0 {
		return
	}
	c.Startup.CheckSummary = true
	gone := func(d incident.Decision) bool {
		return slices.Contains(ids, d.Incident.ID)
	}
	s := &c.Startup
	s.Collected = slices.DeleteFunc(s.Collected, gone)
	// The restored summary must not list it as still failing either.
	s.Warm = slices.DeleteFunc(s.Warm, gone)
	for _, id := range ids {
		delete(s.baselined, id)
	}
	c.Low.Opened = slices.DeleteFunc(c.Low.Opened, gone)
	for _, h := range c.Outages {
		h.Held = slices.DeleteFunc(h.Held, gone)
	}
	for _, id := range ids {
		c.env.Incidents.DropAnnouncement(id)
	}
}

// recordCarried hands a held decision to the sink for the audit log only:
// the message names its carrier and delivery drops it. The audit log then
// records every decision when it is made, whether people hear it on its
// own or through the digest or the startup summary.
func (c *Collector) recordCarried(
	ctx context.Context, now time.Time, d incident.Decision, carrier string,
) {
	msg := c.env.Write(d, now)
	msg.Carrier = carrier
	c.env.Sink(ctx, d, msg)
}

// recordDropped is recordCarried for a decision the digest left out. The
// digest tier is meant to be quiet, so this is by design; the note says
// which rule applied, so a reader of the audit log need not guess.
func (c *Collector) recordDropped(
	ctx context.Context, now time.Time, d incident.Decision,
) {
	msg := c.env.Write(d, now)
	msg.Carrier, msg.CarrierNote = CarrierDropped, droppedWhy(d)
	c.env.Sink(ctx, d, msg)
}

// droppedWhy words the rule that left d out of the digest.
func droppedWhy(d incident.Decision) string {
	if d.Action == incident.Resolve {
		return "digest-only: a short blip nobody was told about"
	}
	return "digest-only: an update the digest does not list (" +
		string(d.Reason) + ")"
}

// risesToPage reports an update that took a held incident to the page
// tier when no page reached the pagers for it yet: the hold folded the
// update into its entry, which the pagers never receive, so it is paged
// now. Without it the incident would page nobody until it resolved.
func (c *Collector) risesToPage(d incident.Decision) bool {
	return d.Incident.Tier == incident.Page &&
		!c.env.Incidents.PageOpen(d.Incident.ID)
}

// pageOnly sends d to the paging providers alone and remembers that the
// incident paged, so its resolve reaches them too. carrier names the
// message that tells chat about it instead.
func (c *Collector) pageOnly(
	ctx context.Context, now time.Time, d incident.Decision, carrier string,
) {
	msg := c.env.Write(d, now)
	msg.PagingOnly, msg.ChatCarrier = true, carrier
	c.env.Incidents.RecordPaged(d.Incident.ID, true)
	c.env.Sink(ctx, d, msg)
}

// lowerAtPagers sends a held incident's lowering (ReasonTierLowered) to
// the paging tools while its alert is open there, and reports whether it
// did. A listing carries the incident to chat, but the pagers would keep
// a critical alert until the resolve. It is no page: nothing is recorded
// as paged.
func (c *Collector) lowerAtPagers(
	ctx context.Context, now time.Time, d incident.Decision, carrier string,
) bool {
	if d.Reason != incident.ReasonTierLowered ||
		!c.env.Incidents.PageOpen(d.Incident.ID) {
		return false
	}
	msg := c.env.Write(d, now)
	msg.PagingOnly, msg.ChatCarrier = true, carrier
	c.env.Sink(ctx, d, msg)
	return true
}

// closeUnannounced settles a held incident that resolved before anyone was
// told: nobody hears of it, so the held announcement is dropped, not
// delivered. If it had paged, its paging alert is closed with a
// paging-only resolve: the paging providers were told, and without it
// their alert would stay open. carrier names the message that would have
// carried the announcement, for the audit log.
func (c *Collector) closeUnannounced(
	ctx context.Context, now time.Time, d incident.Decision, carrier string,
) {
	c.env.Incidents.DropAnnouncement(d.Incident.ID)
	if !d.Incident.Delivery.OpenAtPagers() {
		c.recordCarried(ctx, now, d, carrier)
		return
	}
	msg := c.env.Write(d, now)
	msg.PagingOnly, msg.ChatCarrier = true, carrier
	c.env.Incidents.RecordPaged(d.Incident.ID, false)
	c.env.Sink(ctx, d, msg)
}
