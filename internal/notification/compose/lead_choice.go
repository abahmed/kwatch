package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// specificLead is a lead for a case the evidence names exactly. why
// marks one that says why, so the Short needs no second sentence.
type specificLead struct {
	lead func(caseFacts) (string, bool)
	why  bool
}

// specificLeads are tried in order: the first that applies is the lead.
var specificLeads = []specificLead{
	{unconfirmedLead, false}, {leftoverLead, true}, {logBurstLead, false},
	{sharedBackendLead, true}, {logMissingLead, true},
	{atZeroLead, true}, {refusingStoreLead, true},
	{releaseLeads, true}, {regressionLead, false}, {archLead, true},
	{firstRolloutLead, false},
	{createdLead, false}, {volumeHeldLead, true}, {provisionerLead, true},
	{finalizerLead, true}, {attachmentLead, true},
	{removedDependencyLead, true}, {removalLead, true},
	{targetPortLead, true}, {joinedLead, true},
}

func leadText(f caseFacts) string {
	text, _ := chosenLead(f)
	return text
}

// chosenLead is the lead sentence and whether it states why.
func chosenLead(f caseFacts) (string, bool) {
	if len(causeTeaser(f)) > 0 {
		return communityLead(f), false
	}
	for _, s := range specificLeads {
		if text, ok := s.lead(f); ok {
			return text, s.why
		}
	}
	p := f.p
	switch {
	case policyBlocksCall(p.Cause):
		return policyBlockLead(f), true
	case p.Cause != nil && p.Cause.Root.Kind == explain.KindFailureSignature:
		// Without the kind of error in it, the lead leaves the why to
		// the quote that follows.
		text := signatureLead(f)
		return text, !strings.HasSuffix(text, sameError)
	case leadIsNodes(f):
		return nodesLead(f), false
	case leadIsGroup(f):
		return groupLead(f), false
	case selfCause(p.Cause):
		return selfLead(f), selfStartClause(f) != ""
	case ownLogCause(p.Cause):
		// The cause is told by its own sentence, not in the lead.
		return ownLead(f), false
	case ownCause(p.Cause):
		return ownCauseLead(f), true
	case blamedChange(f) != nil:
		return changeLead(f), true
	case p.Cause != nil && rootFinding(p, f.members) == nil:
		text := causedLead(f)
		return text, text != ownLead(f)
	}
	if text, ok := probeLead(f); ok {
		return text, true
	}
	return ownLead(f), false
}

// refusingStoreLead leads with a store that turns its callers away. Its
// creation or last change is beside the point, and what the store itself
// reports, such as a failed hook, says less.
func refusingStoreLead(f caseFacts) (string, bool) {
	c := f.p.Cause
	if c == nil || c.Rule != explain.RuleStoreRefuses ||
		c.Root != f.p.Root {
		return "", false
	}
	return causeLink(c, f.leadName(c.Root)+" turns its callers away",
		"it "+causeWordsFor(c)), true
}
