package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// resolveNote closes an incident. Its lead follows how the incident
// ended: "service-b in shop is healthy again." after a fix or a
// recovery, "Node n1 is gone and its pods were rescheduled." after a
// node was deleted. A superseded incident never claims that anything
// is healthy: its failures now belong to another incident.
func resolveNote(f caseFacts) (string, []sentence) {
	p := f.p
	if p.SupersededBy != "" {
		return marker(p), movedNote(f)
	}
	subject := deletedSubject(f, resolveSubject(f))
	if rest, ok := strings.CutPrefix(string(f.reason),
		incident.StoppedTrackingPrefix); ok {
		return notification.MarkerStopped, stoppedTracking(f, subject, rest)
	}
	lead := sentence{part: partLead,
		text: withHeldBack(resolveLead(f, subject), f.heldBack)}
	out := []sentence{lead}
	out = append(out, alertResolvedSentences(f)...)
	out = append(out, causeStateSentences(f, subject)...)
	out = append(out, resolveDetail(f, subject))
	if affected := affectedSentence(p); affected != "" {
		out = append(out, sentence{part: partConsequence, text: affected})
	}
	if !removed(f, subject) {
		out = append(out, changedBeforeRecoverySentences(f)...)
	}
	if last := lastAffected(f, subject); last != "" {
		out = append(out, sentence{part: partProof, text: last})
	}
	out = append(out, historySentences(f)...)
	return notification.MarkerResolved, out
}

// resolveDetail says how long it lasted and what ended it: who fixed
// it, or how it ended when nobody is named ("It was failing for four
// minutes and recovered on its own."). The Community message says how
// long and how it ended only: the cause and the fixer are Pro detail.
func resolveDetail(f caseFacts, subject inventory.EntityID) sentence {
	lasted := "it was " + downWord(f.p) + " for " +
		humanDuration(failedSpan(f.p))
	if f.community {
		return sentence{part: partFollowUp,
			text: sentenceCase(lasted + endedWords(f, subject))}
	}
	cause := resolvedCause(f, subject)
	if fix := resolveFixer(f, subject); fix != "" {
		return sentence{part: partProof,
			text: fix + "; " + lasted + cause + "."}
	}
	if cause != "" {
		return sentence{part: partProof, text: sentenceCase(lasted + cause)}
	}
	return sentence{part: partProof,
		text: sentenceCase(lasted + endedWords(f, subject))}
}

// endedWords say how an incident ended when no fixing change is named:
// " and recovered on its own", "; a rollback fixed it". Nothing for a
// deleted subject or a node, whose lead says how it ended, or when how
// it ended is not known. A recovery with changes listed just before it
// is not said to be on its own: the line naming them follows.
func endedWords(f caseFacts, subject inventory.EntityID) string {
	if removed(f, subject) || subject.Kind == kube.KindNode {
		return ""
	}
	switch f.p.Fix {
	case incident.FixNone:
		if len(changesBeforeRecovery(f)) > 0 {
			return ""
		}
		return " and recovered on its own"
	case incident.FixRollback:
		if rollDirection(f.fix, f.p.Cause, f.p.Fix) == rollForward {
			// The fix set the blamed fields to new values: a revert
			// was followed by a new release.
			return "; a new revision fixed it"
		}
		return "; a rollback fixed it"
	case incident.FixConfig:
		return "; a config change fixed it"
	case incident.FixChange:
		return "; a change fixed it"
	}
	return ""
}

// lastAffected names the root an incident ended on when its resolve
// speaks of the subject a listing announced and the root moved since:
// "Last affected: deployment worker in staging." A shared error is no
// object to name: its key is kwatch's own, and the lead already speaks
// of its workloads.
func lastAffected(f caseFacts, subject inventory.EntityID) string {
	if !f.asAnnounced || zeroID(f.p.Root) || f.p.Root == subject ||
		sharedErrorGroup(f.p) {
		return ""
	}
	return lastAffectedLead + describe(f.p.Root) + "."
}

// lastAffectedLead starts the line naming the root a listed incident
// ended on; Recovered keeps that line beside a carried lead.
const lastAffectedLead = "Last affected: "

// affectedSentence says how many pods failed at the widest: "Three
// pods were affected." One pod is the subject itself, so it says
// nothing.
func affectedSentence(p incident.Incident) string {
	if n := p.Journal.Widest.Pods; n > 1 {
		return upperFirst(plural(n, "pod")) + " were affected."
	}
	return ""
}

// resolveFixer names who fixed it; nobody fixed a deletion.
func resolveFixer(f caseFacts, subject inventory.EntityID) string {
	if removed(f, subject) {
		return ""
	}
	if fix := fixedByPhrase(f); fix != "" {
		return fix
	}
	return fixPhrase(f)
}

// removed reports that the subject ended because it was deleted, alone
// or with its namespace, not because it recovered. A node has its own
// wording.
func removed(f caseFacts, subject inventory.EntityID) bool {
	if subject.Kind == kube.KindNode {
		return false
	}
	return slices.Contains(f.p.Removed, subject) ||
		deletedFailing(f, subject) ||
		(f.p.NamespaceRemoved && subject.Namespace == f.p.Root.Namespace)
}

// deletedSubject is the object whose deletion ended a failure that
// never recovered (incident.DeletedFailing), which the resolve is then
// about, else subject. A shared-error group ends on its workloads and
// keeps its subject, and a node keeps its own wording.
func deletedSubject(
	f caseFacts, subject inventory.EntityID,
) inventory.EntityID {
	gone := f.p.DeletedFailing
	if zeroID(gone) || sharedErrorGroup(f.p) ||
		subject.Kind == kube.KindNode {
		return subject
	}
	return gone
}

// deletedFailing reports a subject deleted before it got well; never a
// node, which has its own wording.
func deletedFailing(f caseFacts, subject inventory.EntityID) bool {
	return !zeroID(subject) && f.p.DeletedFailing == subject &&
		subject.Kind != kube.KindNode
}

// deletedWhileFailing says that subject was deleted before it got
// well: a Job "was deleted after it failed; it never completed", any
// other object "was deleted while failing".
func deletedWhileFailing(subject inventory.EntityID) string {
	if subject.Kind == kube.KindJob {
		return "was deleted after it failed; it never completed"
	}
	return "was deleted while failing"
}

// resolution says how the subject ended: gone, replaced or healthy.
func resolution(f caseFacts, subject inventory.EntityID) string {
	switch {
	case removed(f, subject) && f.p.NamespaceRemoved:
		return "was deleted with its namespace"
	case deletedFailing(f, subject):
		return deletedWhileFailing(subject)
	case removed(f, subject):
		return "was deleted"
	}
	if subject.Kind != kube.KindNode {
		return "is healthy again"
	}
	switch {
	case nodeDeleted(f, subject):
		return "is gone and its pods were rescheduled"
	case f.p.Fix == incident.FixNodeReplaced:
		return "was replaced and its pods were rescheduled"
	}
	if apiOutage(f) {
		return nodeRecovered(f) +
			", and the Kubernetes API is reachable again"
	}
	return nodeRecovered(f)
}

// nodeDeleted reports that the change which ended the incident deleted
// the node.
func nodeDeleted(f caseFacts, node inventory.EntityID) bool {
	return f.fix != nil && f.fix.Deleted && f.fix.Entity == node
}

// downWord is "down" for an incident that paged, "failing" otherwise. An
// incident moved to another root was paged for the first one: what the
// current root did is "failing", which it does not overstate.
func downWord(p incident.Incident) string {
	if p.Tier == incident.Page && !movedAway(p) {
		return "down"
	}
	if onlySlow(p) {
		return "slow"
	}
	return "failing"
}

// fixPhrase says who fixed it and how, when the fixing change is known:
// "alice rolled back to revision 13 at 14:09". A deleted node and the
// node controller's own taints were already said or are nobody's fix.
func fixPhrase(f caseFacts) string {
	fix, p := f.fix, f.p
	if fix == nil || systemChange(*fix) || nodeDeleted(f, fix.Entity) {
		return ""
	}
	who := actorOr(fix.Actor, "Someone")
	at := " at " + clock(fix.At)
	switch {
	case fix.Revision != "" &&
		rollDirection(fix, p.Cause, p.Fix) == rollBack:
		return who + " " + rolledBackWords(fix, p.Cause) + at
	case fix.Revision != "":
		return who + " rolled out revision " + fix.Revision + at
	case len(fix.Fields) > 0:
		return who + " changed " + fieldWords(fix.Fields[0].Path) + at
	}
	return who + " changed " + nameFrom(p.Root, fix.Entity) + at
}

// resolvedCause says, in the resolve, what the incident was blamed on:
// " because node n3 was low on memory". The resolve is the message
// people read when they come back, so it carries the cause. A workload
// blamed for itself names none.
func resolvedCause(f caseFacts, subject inventory.EntityID) string {
	cause := f.p.Cause
	if cause == nil || cause.Rule == explain.RuleSelf || cause.Root == subject ||
		checkedCause(f, subject) {
		// A checked cause was said above, as it is now.
		return ""
	}
	return " because " + pastTense(causePhrase(cause, subject))
}

// pastTense moves the cause's verb into the past: "is low on memory"
// becomes "was low on memory".
func pastTense(text string) string {
	for _, r := range [][2]string{
		{" is ", " was "}, {" are ", " were "}, {" has ", " had "},
		{" does ", " did "}, {" keeps ", " kept "}, {" refuses ", " refused "},
		{" cannot ", " could not "},
	} {
		done := false
		text = outsideQuotes(text, func(part string) string {
			if done || !strings.Contains(part, r[0]) {
				return part
			}
			done = true
			return strings.Replace(part, r[0], r[1], 1)
		})
	}
	return text
}

// stoppedTracking closes an incident that ended at its still-broken cap,
// so the message must not say it is healthy. Its lead names the
// condition that held: the workload short of replicas, or, with
// incident.StillCrashingNote, a container that keeps crashing; a
// subject that has no replicas "has not recovered". rest is
// the reason after its prefix, "2h; coverage check continues". The
// warning that it is still not healthy is a follow-up, not proof, so
// a Community message keeps it.
func stoppedTracking(
	f caseFacts, subject inventory.EntityID, rest string,
) []sentence {
	span, _, _ := strings.Cut(rest, ";")
	if strings.HasSuffix(rest, incident.UnconfirmedNote) {
		return unconfirmedRecovery(f, subject, span)
	}
	state := " has not recovered."
	switch {
	case incident.StillCrashing(f.reason):
		state = " still has a container that keeps crashing."
	case incident.IsWorkload(subject.Kind):
		state = " is still short of replicas."
	}
	return []sentence{
		{part: partLead, text: capitalName(subject,
			f.leadName(subject)+state)},
		{part: partFollowUp, text: "kwatch stopped watching this " +
			"after " + strings.TrimSpace(span) + "; it is still not " +
			"healthy, so check it yourself."},
	}
}

// unconfirmedRecovery words the end of a hold for missing data: kwatch
// waited, could not see the object, and says so instead of claiming a
// recovery or a failure.
func unconfirmedRecovery(
	f caseFacts, subject inventory.EntityID, span string,
) []sentence {
	return []sentence{
		{part: partLead, text: capitalName(subject,
			f.leadName(subject)+": kwatch can't confirm this "+
				"recovered.")},
		{part: partFollowUp, text: "It could not watch it for " +
			strings.TrimSpace(span) + " and stopped checking. Look " +
			"at it yourself."},
	}
}
