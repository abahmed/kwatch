package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// leadSentences writes what broke and why in one sentence.
func leadSentences(f caseFacts) []sentence {
	subject := leadSubject(f)
	if workload, ok := removalSubject(f); ok {
		// The lead starts with the workload, not the removed node.
		subject = workload
	}
	text := capitalName(subject, leadText(f))
	if subject == kube.KwatchSelf {
		// The product's name is lowercase wherever it starts a sentence.
		text = leadText(f)
	}
	_, why := chosenLead(f)
	return []sentence{{part: partLead, text: endSentence(text),
		shortSwap: startShortSwap(f), saysWhy: why,
		carries: leadCarries(text)}}
}

// leadIsGroup reports an incident caused by a place failing as a whole:
// a zone or a node pool.
func leadIsGroup(f caseFacts) bool {
	if f.p.Cause == nil {
		return false
	}
	kind := f.p.Cause.Root.Kind
	return kind == kube.KindZone || kind == kube.KindNodePool
}

// groupLead leads with the zone or node pool that fails as a whole: the
// place is the news, not whichever of its nodes or pods happens to be
// the worst. "Zone zone-b (prod-eu-1) is failing as a whole: two nodes
// have not reported for about two minutes". The count is of the nodes
// in that condition only (sameReasonNodes).
func groupLead(f caseFacts) string {
	text := upperFirst(f.leadName(f.p.Cause.Root)) + " " +
		causeWordsFor(f.p.Cause)
	nodes, state := sameReasonNodes(f)
	switch {
	case nodes == 0 || state == "":
		return text
	case nodes == 1:
		return text + ": one node " + state
	}
	return text + ": " + numberWord(nodes) + " nodes " + pluralPredicate(state)
}

// failingNodes counts the distinct nodes among the members (one node
// can have several findings) and words the condition of the most severe
// one as a predicate.
func failingNodes(f caseFacts) (int, string) {
	worst, found := worstNodeFinding(f)
	if !found {
		return 0, ""
	}
	return len(nodesWithReason(f, "")), nodeState(worst)
}

// blamedChange is the change the lead blames, or nil. A change is not
// blamed when the changed object's own condition says more: "service
// service-b has no endpoints" beats "service service-b changed". Taints
// the node controller sets are not anybody's change at all.
func blamedChange(f caseFacts) *inventory.Change {
	cause := f.p.Cause
	if cause == nil || cause.Change == nil || systemChange(*cause.Change) ||
		staleChange(f.members) {
		return nil
	}
	if cause.Rule == explain.RuleAccountMissingAtCreate ||
		cause.Rule == explain.RowNodePullsThrottled ||
		cause.Rule == explain.RuleNodeAgentAbsent ||
		cause.Rule == explain.RuleClaimSelectedNodeGone {
		// "service account api does not exist" says more than the
		// deletion that made it so, and a kubelet holding pulls back
		// more than the node's arrival, and a node agent without a pod
		// more than the template edit before it.
		return nil
	}
	change := cause.Change
	if change.Created && change.Entity == cause.Root &&
		standingDefect[cause.Rule] {
		return nil
	}
	if change.Entity == f.p.Root && !incident.IsWorkload(f.p.Root.Kind) &&
		rootFinding(f.p, f.members) != nil {
		return nil
	}
	return change
}

// systemChange reports a change Kubernetes made by itself
// (incident.SystemChange).
func systemChange(change inventory.Change) bool {
	return incident.SystemChange(change)
}

// changeLead blames a change: "service-b is down in shop after the
// 14:02 release of service-b:2.3".
func changeLead(f caseFacts) string {
	workload := affectedWorkload(f)
	text := shortName(workload) + " " + subjectState(f.p, workload)
	if f.p.State == incident.Flapping {
		text = shortName(workload) + " " + flappingState(f)
	}
	if workload.Namespace != "" {
		text += " in " + workload.Namespace
	}
	return changeLink(f.p.Cause, text+f.clusterTag(),
		changePhrase(*blamedChange(f), workload)) + newPodsNotReady(f)
}

func stateWords(p incident.Incident) string {
	if p.Tier == incident.Page && !setupOnly(p) {
		return "is down"
	}
	if onlySlow(p) {
		return "is slow"
	}
	return "is failing"
}

// subjectState is stateWords for subject, in the rule's words for the
// node of setupOnly.
func subjectState(p incident.Incident, subject inventory.EntityID) string {
	if setupOnly(p) && subject == p.Cause.Root {
		return "cannot set up the pods it is given"
	}
	return stateWords(p)
}

// setupOnly reports an incident that blames a node only for the pods it
// cannot set up. The node is Ready: it is not down.
func setupOnly(p incident.Incident) bool {
	return p.Cause != nil && p.Cause.Root.Kind == kube.KindNode &&
		p.Cause.Rule == explain.RuleNodeCannotStartPods
}

// changePhrase names a change the way people refer to it: "the 14:02
// release of service-b:2.3" or "the 14:02 change to config map cfg".
func changePhrase(change inventory.Change, workload inventory.EntityID,
) string {
	at := "the " + clock(change.At)
	if change.Entity != workload && change.Entity.Name != "" {
		return at + " " + changeNoun(change) + " " +
			nameFrom(workload, change.Entity)
	}
	if !incident.IsWorkload(workload.Kind) {
		if change.Deleted {
			return at + " deletion"
		}
		if len(change.Fields) > 0 {
			return at + " change to its " +
				fieldNoun(change.Fields[0].Path)
		}
		return at + " change"
	}
	if change.Created {
		return at + " creation"
	}
	if scaleOnly(change) {
		return at + " " + scaleNoun(change)
	}
	if image := releasedImage(change); image != "" {
		return at + " release of " + image
	}
	return at + " release"
}

// changeNoun is what happened to another object: "change to",
// "deletion of", "removal of" a node, or "creation of".
func changeNoun(change inventory.Change) string {
	switch {
	case change.Deleted && change.Entity.Kind == kube.KindNode:
		return "removal of"
	case change.Deleted:
		return "deletion of"
	case change.Created:
		return "creation of"
	}
	return "change to"
}

// releasedImage is the new image of a release, or "".
func releasedImage(change inventory.Change) string {
	for _, field := range change.Fields {
		if _, added := addedContainer(change, field.Path); added {
			// The image of a container the release added is not the
			// version it released.
			continue
		}
		if lastSegment(field.Path) == "image" && field.After != "" {
			return field.After
		}
	}
	return ""
}

// ownCauseLead blames the subject's own configuration: "cart in shop
// keeps running out of memory because its memory limit is too low for
// normal use".
func ownCauseLead(f caseFacts) string {
	subject := affectedWorkload(f)
	return causeLink(f.p.Cause, symptomState(f, subject),
		causeWordsFor(f.p.Cause))
}

// selfCause reports a cause that blames nothing but the subject itself.
func selfCause(cause *rootcause.CauseRecord) bool {
	return cause != nil && (cause.Rule == explain.RuleSelf ||
		cause.Rule == explain.RuleCalledServiceBackendsFailing)
}

// selfLead is the subject's state. "It is failing because it is
// failing on its own" says nothing, so the lead stops before "because";
// a fatal line at start says why, and follows it (selfStartClause).
func selfLead(f caseFacts) string {
	return symptomState(f, symptomSubject(f)) + selfStartClause(f)
}

// causedLead blames another entity: "api in shop is crash looping
// because secret db-creds does not exist".
func causedLead(f caseFacts) string {
	if deniedCause(f.p.Cause) {
		return deniedLead(f)
	}
	if lead, ok := tlsLead(f); ok {
		return lead
	}
	subject := symptomSubject(f)
	why := casePhrase(f, f.p.Cause, subject)
	if why == "it "+fallbackCauseWords || f.p.Cause.PreviousFails ||
		leftoverOnly(f) {
		// "service-a is failing because it is failing" says nothing, nor
		// does a release whose previous version fails the same way
		// (previousFailsSentences): the state alone is said.
		return ownLead(f)
	}
	symptom, own := symptomOf(f, subject)
	if own && f.p.Cause.Root == subject {
		return rootRoleLead(symptom, why)
	}
	return causeLink(f.p.Cause, symptom, why)
}

// rootRoleLead joins the subject's own state to what it does to the
// others when it is the cause's root: that role does not explain its
// own state, so no "because". "cert-manager keeps crashing, so the
// objects it reconciles are not updated"; "node-local-dns keeps
// crashing; it holds the resolver address that lookups time out on".
func rootRoleLead(symptom, why string) string {
	failing := "it " + fallbackCauseWords + ", so "
	if rest, ok := strings.CutPrefix(why, failing); ok {
		return symptom + ", so " + rest
	}
	return symptom + "; " + why
}

// leftoverOnly reports a lead that joined the incident only as a
// leftover, of its root or of anything but its cause's root, not
// through its cause: no "because" for it. A leftover of one removed
// install is not explained by another one's Service.
func leftoverOnly(f caseFacts) bool {
	if !f.ok || zeroID(f.lead.Leftover) {
		return false
	}
	return f.lead.Leftover == f.p.Root ||
		f.p.Cause == nil || f.lead.Leftover != f.p.Cause.Root
}

// symptomState is the subject and what is wrong with it, short enough
// to be followed by its cause. A symptom that already names the cause,
// or is the cause's own finding, is said as "is failing" instead.
func symptomState(f caseFacts, subject inventory.EntityID) string {
	text, _ := symptomOf(f, subject)
	return text
}

// symptomOf is symptomState, and whether it says the subject's own
// condition ("keeps crashing") rather than the incident's state words.
func symptomOf(f caseFacts, subject inventory.EntityID) (string, bool) {
	name := f.leadName(subject)
	if f.p.State == incident.Flapping {
		return name + " " + flappingState(f), true
	}
	if !f.ok || f.lead.Entity == f.p.Cause.Root || nodeStateOfWorkload(f) ||
		!f.owns(subject, f.lead.Entity) {
		return name + " " + stateWords(f.p), false
	}
	state := beforeColon(leadState(f))
	if namesCause(f, subject, state) {
		return name + " " + stateWords(f.p), false
	}
	return name + " " + state, state != fallbackCauseWords
}

// nodeStateOfWorkload reports a lead finding that is a node's while the
// cause is a workload (one that fills the disks of its nodes): the
// node's state ("has crossed its eviction threshold") is not the
// workload's to be told.
func nodeStateOfWorkload(f caseFacts) bool {
	return f.lead.Entity.Kind == kube.KindNode &&
		incident.IsWorkload(f.p.Cause.Root.Kind)
}

// beforeColon keeps what comes before a colon: "cannot start: its
// configuration references something missing" becomes "cannot start".
func beforeColon(text string) string {
	before, _, _ := cutOutsideQuotes(text, ": ")
	return before
}

// ownLead is about the root's own condition, or a failure without an
// outside cause. What was checked and found fine is said by
// checkedSentences, after the lead.
func ownLead(f caseFacts) string {
	return subjectWithState(f, f.p.Root)
}

func subjectWithState(f caseFacts, subject inventory.EntityID) string {
	name := f.leadName(subject)
	if cause := f.p.Cause; cause != nil && cause.Root == subject {
		name += sourceClause(cause)
	}
	switch {
	case f.p.State == incident.Flapping:
		return name + " " + flappingState(f)
	case onlyAdvisory(f.members):
		// Only configuration risks remain: nothing is failing.
		return name + " is no longer failing"
	case !f.ok:
		return name + " " + stateWords(f.p)
	case !f.owns(subject, f.lead.Entity):
		// Another object's finding is not subject's state.
		return name + " " + f.othersState(subject)
	}
	return name + " " + withReplicaCount(f, leadState(f))
}

// causePhrase states the cause relative to the subject: "node n1 is low
// on memory" or "no node has enough cpu".
func causePhrase(cause *rootcause.CauseRecord, subject inventory.EntityID,
) string {
	root := cause.Root
	switch {
	case root.Kind == rootcause.KindScheduling:
		return schedulingWords(root)
	case root.Kind == kube.KindContainer && len(cause.RootFindings) > 0:
		return containerPhrase(root, cause.RootFindings[0].Summary)
	case len(cause.RootFindings) > 0 && root.Name != "":
		return causeRootName(cause, subject) + " " + beforeColon(
			findingState(cause.RootFindings[0]))
	case ownCause(cause):
		return causeWordsFor(cause)
	case !knownRule(cause) && readableSummary(cause):
		return lowerFirst(clauseText(cause.Summary))
	case root == subject:
		return "it " + causeWordsFor(cause)
	}
	return causeRootName(cause, subject) + " " + causeWordsFor(cause)
}

// containerPhrase names a failing container of the subject's pods by
// its role: "its init container migrate keeps crashing".
func containerPhrase(id inventory.EntityID, summary string) string {
	_, name := splitContainer(id.Name)
	role := "container"
	for _, helper := range []string{"init", "sidecar"} {
		if hasPrefixFold(summary, helper+" container") {
			role = helper + " container"
		}
	}
	state := predicate(id, summary)
	if strings.HasPrefix(state, "has ") {
		// "has an init container that keeps crashing"
		if _, rest, ok := strings.Cut(state, " that "); ok {
			state = rest
		}
	}
	return "its " + role + " " + name + " " + state
}
