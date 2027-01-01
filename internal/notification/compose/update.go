package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// maxUpdate bounds an update: only what changed, in one or two
// sentences.
const maxUpdate = 2

// updateSentences say only what changed since the last message.
func updateSentences(f caseFacts) []sentence {
	build, _ := sentencesFor(f.reason)
	return build(f)
}

// sentencesFor picks the sentence builder of a decision reason. known is
// false for a reason compose has no rule for (such as a free-text resolve
// reason); the builder is then the material-change one. Every value in
// incident.AllReasons must be known (see TestEveryReasonIsHandled).
func sentencesFor(
	reason incident.Reason,
) (build func(caseFacts) []sentence, known bool) {
	switch reason {
	case incident.ReasonCauseRevised:
		return revisedSentences, true
	case incident.ReasonFlapping:
		return flappingSentences, true
	case incident.ReasonReminder:
		return reminderSentences, true
	case incident.ReasonFixAttempt:
		return attemptSentences, true
	case incident.ReasonFixStillFailing:
		return stillFailingSentences, true
	case incident.ReasonFailingAgain:
		return failingAgainSentences, true
	case incident.ReasonAcknowledged:
		return acknowledgedSentences, true
	case incident.ReasonAckRemoved:
		return ackRemovedSentences, true
	case incident.ReasonMaterialChange:
		return changeSentencesFor, true
	case incident.ReasonTierLowered:
		return loweredSentences, true
	case incident.ReasonFixConfirmed:
		return fixConfirmedSentences, true
	case incident.ReasonStillReturning:
		return stillReturningSentences, true
	case incident.ReasonSettled, incident.ReasonSuperseded:
		// Announce and Resolve decisions never reach updateSentences.
		return changeSentencesFor, true
	}
	return changeSentencesFor, false
}

// changeSentencesFor says what changed: worsening, a rollout, a changed
// fact, or else the case restated. A rise in tier is said whatever else
// changed: an escalation that arrives with other news must not read as
// routine churn.
func changeSentencesFor(f caseFacts) []sentence {
	if alert := alertUpdateSentences(f); len(alert) > 0 {
		return alert
	}
	if text, ok := releaseFailedText(f, true); ok {
		// The rollout stopped: the message changes its title to the
		// failed release instead of saying "now failing" again; the
		// cause line follows it.
		lead := sentence{part: partLead, text: endSentence(text)}
		out := append([]sentence{lead}, strongestProof(f)...)
		return append(out, raisedSentences(f)...)
	}
	if worse := worseningSentences(f); len(worse) > 0 {
		return append(worse, raisedSentences(f)...)
	}
	if text, ok := firstRolloutLead(f); ok {
		// Its program may have written why only after the first message.
		out := append([]sentence{{part: partLead, text: capitalName(
			leadSubject(f), endSentence(text))}}, raisedSentences(f)...)
		return append(out, strongestProof(f)...)
	}
	if changed := changedSentences(f); len(changed) > 0 {
		return append(changed, raisedSentences(f)...)
	}
	// Nothing specific is known to have changed: restate the case, and
	// say what is news when the tier rose.
	out := append(leadSentences(f), raisedSentences(f)...)
	return append(out, strongestProof(f)...)
}

// raisedSentences say that an incident got louder since the last
// message: "This is now critical." Without a rise they say nothing, so a
// restated case never claims news it does not have.
func raisedSentences(f caseFacts) []sentence {
	if !f.p.Delivery.TierRaised() {
		return nil
	}
	words := map[incident.Tier]string{incident.Page: "critical",
		incident.Notify: "a warning"}
	word, ok := words[f.p.Tier]
	if !ok {
		return nil
	}
	return []sentence{{part: partLead, text: "This is now " + word + "."}}
}

// revisedSentences restate the case under its new cause, led by what
// the thread now learns: "Cause now known: Node n3 is low on memory."
// A cause that replaces one already told says "Cause changed:" instead.
// A revision that explains nothing the thread was told failing has no
// cause to announce: what was told recovered first, and the lead tells
// what is left as it is. Nor has one that blames the subject alone with
// no reason: its own failure is the symptom, not a cause found.
func revisedSentences(f caseFacts) []sentence {
	lead := leadSentences(f)
	label := "Cause now known: "
	replaced := f.p.Pending.CauseReplaced()
	if replaced {
		label = "Cause changed" + changeWords(f) + ": "
	}
	switch {
	case f.possible != nil:
		// Two causes fit alike: the lead says that none is confirmed.
		label = ""
	case !replaced && !explainsTold(f):
		// The cause found is no cause of what the thread was told.
		label = ""
		lead = toldRecoveredLead(f, lead)
	case !replaced && selfCause(f.p.Cause) && !lead[0].saysWhy:
		label = ""
	}
	lead[0].text = label + lead[0].text
	lead = append(lead, strongestProof(f)...)
	return append(lead, formerRootSentences(f)...)
}

// changeWords say what a revision that replaces a told cause is made
// of, so the reader knows why it changed and which diagnosis it replaces:
// " (new evidence; earlier: api in shop)".
func changeWords(f caseFacts) string {
	var parts []string
	if why := f.p.CauseWhy(); why != "" {
		parts = append(parts, why)
	}
	former := f.p.FormerRoot()
	if former != (inventory.EntityID{}) &&
		former != leadSubject(f) && former.Kind != rootcause.KindScheduling {
		// The scheduler's reason is no object a reader was told about.
		parts = append(parts, "earlier: "+f.objectName(former))
	}
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, "; ") + ")"
}

func strongestProof(f caseFacts) []sentence {
	var proof []sentence
	for _, s := range writeAll(f, noteWriters) {
		// An own-log cause quotes the line that would be the proof.
		if s.part == partProof || ownLogCause(f.p.Cause) &&
			strings.HasPrefix(s.text, LikelyCausePrefix) {
			proof = append(proof, s)
		}
	}
	arranged := arrange(proof)
	return limitSentences(arranged, 1)
}

func flappingSentences(f caseFacts) []sentence {
	return []sentence{
		{part: partLead, text: capitalName(leadSubject(f),
			f.leadName(leadSubject(f))) + " " + flappingUpdate(f) +
			plural(len(f.p.Cycles), "time") + " recently."},
		{part: partFollowUp, text: "kwatch will write again when it stays " +
			"healthy or fails differently."},
	}
}

// changedSentences read the newest timeline entries: members that
// joined ("It's spreading to …") or recovered.
func changedSentences(f caseFacts) []sentence {
	current := map[inventory.EntityID][]detection.Finding{}
	for _, s := range failing(f.members) {
		current[s.Entity] = append(current[s.Entity], s)
	}
	var spread []detection.Finding
	var ended []inventory.EntityID
	told := toldFailures(f.p)
	named := map[inventory.EntityID]bool{}
	for _, e := range newEvents(f.p) {
		if e.Entity == nil || e.StillFailing {
			// A member that left while its object still fails moved or
			// was reworded: it did not recover.
			continue
		}
		recovered := strings.HasPrefix(e.Text, incident.RecoveredPrefix)
		active := len(current[*e.Entity]) > 0
		s, news := newsOf(current[*e.Entity], e.Text, told)
		switch {
		case recovered && !active && !slices.Contains(ended, *e.Entity):
			ended = append(ended, *e.Entity)
		case !recovered && news && !named[s.Entity]:
			named[s.Entity] = true
			spread = append(spread, s)
		}
	}
	out := recoveredSentences(f, ended)
	out = append(out, spreadSentences(f, spread, told)...)
	return limitSentences(arrange(out), maxUpdate)
}

// newsOf is the failing finding of an object that a new timeline entry
// brings and the last message did not tell: the object's last finding,
// else the one the entry states. A failure that came back between two
// messages is no news.
func newsOf(
	all []detection.Finding, text string, told toldState,
) (detection.Finding, bool) {
	if len(all) == 0 {
		return detection.Finding{}, false
	}
	if last := all[len(all)-1]; !told.still(last.Entity, last.Summary) {
		return last, true
	}
	for _, s := range all {
		if saysSummary(text, s.Summary) && !told.still(s.Entity, s.Summary) {
			return s, true
		}
	}
	return detection.Finding{}, false
}

// newEvents are the timeline entries the last delivered message did not
// report: every entry after the first Reported ones. Without that mark
// (after a restart) it falls back to the most recent evaluation.
func newEvents(p incident.Incident) []incident.Event {
	if !p.ReportedKnown {
		return latestEvents(p)
	}
	if p.Reported >= len(p.Timeline) {
		return nil
	}
	return p.Timeline[max(p.Reported, 0):]
}

// latestEvents are the timeline entries written in the most recent
// evaluation, which share its timestamp.
func latestEvents(p incident.Incident) []incident.Event {
	n := len(p.Timeline)
	if n == 0 {
		return nil
	}
	last := p.Timeline[n-1].At
	start := n - 1
	for start > 0 && p.Timeline[start-1].At.Equal(last) {
		start--
	}
	return p.Timeline[start:]
}

func limitSentences(sentences []sentence, n int) []sentence {
	if len(sentences) > n {
		return sentences[:n]
	}
	return sentences
}
