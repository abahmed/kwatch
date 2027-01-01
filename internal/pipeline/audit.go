package pipeline

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/redact"
)

var auditActions = map[incident.Action]audit.Action{
	incident.Announce: audit.ActionCreate,
	incident.Update:   audit.ActionUpdate,
	incident.Resolve:  audit.ActionResolved,
}

var tierNames = map[incident.Tier]string{
	incident.Silent: "silent", incident.Digest: "digest",
	incident.Notify: "notify", incident.Page: "page",
}

// AuditEntry records one decision and the message it produced.
func AuditEntry(
	d incident.Decision, m notification.Message, at time.Time,
) audit.Entry {
	p := d.Incident
	entry := audit.Entry{
		Timestamp: at, Action: auditActions[d.Action], Incident: p.ID,
		Namespace:      p.Root.Namespace,
		Severity:       m.Route.Severity,
		Root:           p.Root.String(),
		Tier:           tierNames[p.Tier],
		Revision:       p.Revision,
		AffectedCount:  len(p.Impact),
		CauseState:     causeState(p),
		Confidence:     m.Confidence,
		DecisionReason: string(d.Reason),
		ContentHash:    contentHash(d) + confirmedPart(m),
		Previous:       p.Previous,
		Delivery:       m.Carrier,
		DeliveryNote:   m.CarrierNote,
		Considered:     p.Considered,
		Evidence:       evidenceChecks(d.Facts.Report),
		ReadSteps:      readSteps(d.Facts.Report, m.Steps),
	}
	switch {
	case m.PagingOnly:
		entry.Delivery = "paging"
	case m.SkipPaging && entry.Delivery == "":
		entry.Delivery = "chat"
	}
	entry.Reason, entry.RoutedReasons = auditReasons(m.Route)
	entry.Steps, entry.StepsMore = auditSteps(m.Steps, objectNames(p))
	if m.Listed != nil {
		entry.Opened, entry.Resolved = m.Listed.Opened, m.Listed.Resolved
		entry.Risks, entry.Items = m.Listed.Risks, m.Listed.Items
		entry.Ongoing = m.Listed.Ongoing
		entry.Lines, entry.Summaries = m.Listed.Lines, m.Listed.Summaries
	}
	if p.ID == "" {
		summaryEntry(&entry, m)
	}
	if p.Cause != nil {
		entry.RootCause = redact.Stored(p.Cause.Summary)
	}
	linkedFields(&entry, d)
	entry.Level = audit.LevelFor(entry.Tier)
	entry.Message = audit.Describe(entry)
	return entry
}

// linkedFields names what the messages are about when it is not the
// root, and, for a resolve, the incident it moved into.
func linkedFields(entry *audit.Entry, d incident.Decision) {
	p := d.Incident
	if d.Action == incident.Resolve {
		entry.Into = p.SupersededBy
	}
	if !p.Subject.IsZero() && p.Subject != p.Root {
		entry.Subject = p.Subject.String()
	}
}

// auditReasons are the reasons of the failures that hold, and the
// reasons the message was routed with when those are more: an update
// still routes on what earlier messages named, which is history.
func auditReasons(r notification.Route) (shown, routed string) {
	shown = strings.Join(r.ShownReasons(), ",")
	if all := strings.Join(r.Reasons, ","); all != shown {
		routed = all
	}
	return shown, routed
}

// summaryItems bounds the incidents a roll-up entry names.
const summaryItems = 10

// summaryEntry makes the entry of a message that is about several
// incidents (a roll-up, a startup summary, a digest) say so: it has no
// incident, so it names no root, and a roll-up lists its incidents.
func summaryEntry(entry *audit.Entry, m notification.Message) {
	if entry.Action == "" {
		entry.Action = audit.ActionSummary
	}
	entry.Namespace, entry.Root = "", ""
	if len(m.Members) > 0 && entry.Items == nil {
		entry.Items = m.Members[:min(len(m.Members), summaryItems)]
		entry.Opened = len(m.Members)
	}
}

// confirmedPart tells a message that names a confirmed cause from one that
// lists only possibilities. Both may have the same root, and so the same
// fingerprint, but "cause now known" is news.
func confirmedPart(m notification.Message) string {
	if m.Confidence == "" {
		return ""
	}
	return "@confirmed"
}

// contentHash fingerprints what the message says. A reminder states how
// long the incident has been open, so it says something new each time
// even though the incident's fingerprint has not changed.
func contentHash(d incident.Decision) string {
	p := d.Incident
	switch d.Reason {
	case incident.ReasonReminder:
		return p.Digest + "@" + p.Reminded.UTC().Format(time.RFC3339)
	case incident.ReasonAcknowledged, incident.ReasonAckRemoved,
		incident.ReasonFixConfirmed:
		// Told once each: the thread learns something the fingerprint
		// does not carry.
		return p.Digest + "@" + string(d.Reason)
	case incident.ReasonStillReturning:
		// A new count each day ("90 times in 24 hours").
		return p.Digest + "@returns" + strconv.Itoa(p.Revision)
	case incident.ReasonFailingAgain:
		// Each return says its count ("4th time in three hours").
		return p.Digest + "@again" + strconv.Itoa(p.RepeatCount)
	}
	return p.Digest
}

// causeState classifies the explanation. A cause is only the failing
// object itself when it blames the one member entity and no change.
func causeState(p incident.Incident) string {
	if p.Cause == nil {
		return audit.CauseUnknown
	}
	if p.Cause.Change != nil {
		return audit.CauseKnown
	}
	for _, member := range p.Members {
		if member.Entity != p.Cause.Root {
			return audit.CauseKnown
		}
	}
	return audit.CauseSelf
}

// evidenceChecks names each section of the report as "check:status",
// each once.
func evidenceChecks(report []incident.Section) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range report {
		name := s.Check + ":" + s.Status
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// readSteps counts the steps that are commands which change nothing,
// for an investigated decision only: without a report there was nothing
// to run instead.
func readSteps(report []incident.Section, steps []notification.Step) int {
	if len(report) == 0 {
		return 0
	}
	n := 0
	for _, s := range steps {
		if !s.Mutating && s.Command != "" {
			n++
		}
	}
	return n
}
