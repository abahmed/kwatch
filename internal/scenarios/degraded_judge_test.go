package scenarios

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// The degraded judge counts a stated cause as wrong only when it names
// something the label does not allow AND states it as a finding. The
// hedges and proximate causes below are honest answers on degraded
// input, so they are not counted; the lists are explicit on purpose.

// proximateKinds are root kinds that name what is failing right at the
// symptom, not a rival to the labelled root: a scheduler message, a
// failure signature shared by many pods, a finalizer that is not
// handled, and the cluster's DNS and controller-manager components.
var proximateKinds = map[inventory.Kind]bool{
	rootcause.KindScheduling:     true,
	explain.KindFailureSignature: true,
	explain.KindFinalizer:        true,
	"cluster-dns":                true,
	"controller-manager":         true,
}

// proximateRules are rules whose root is the nearest visible cause by
// design: the claim a pod cannot use (the volume behind it is one
// step further), a helper container that blocks its pod and a node that
// cannot set up the pods it is given.
var proximateRules = map[string]bool{
	"claim-not-usable":            true,
	"helper-container-blocks-pod": true,
	// The node that fails to set up its pods. What brought them there, the
	// removal of another node, is not in what is left to read.
	explain.RuleNodeCannotStartPods: true,
}

// watchGapFamily is the family of a watch that dropped and listed again.
const watchGapFamily = "watch-gap"

// forbiddenFamily is the family prefix of a hidden kind.
const forbiddenFamily = "forbidden-"

// degradedWrongRoots lists the entities a degraded replay stated as the
// cause that the label does not allow. family tells which kind the
// replay could not see: a cause that says it could not see that kind
// is honest about it.
func degradedWrongRoots(
	e expectation, owners ownership, got []announcement, family string,
) []string {
	allowed := allowedRoots(e)
	var wrong []string
	for _, a := range got {
		if slices.Contains(e.Unrelated, a.root()) {
			continue
		}
		for _, id := range statedWrong(e, allowed, owners, a, family) {
			if !slices.Contains(wrong, id) {
				wrong = append(wrong, id)
			}
		}
	}
	return wrong
}

// statedWrong is wrongRoots with the degraded judge's exceptions.
func statedWrong(
	e expectation, allowed map[string]bool, owners ownership,
	a announcement, family string,
) []string {
	cause := a.cause()
	if cause == nil || e.Ambiguous && cause.Rival != nil ||
		hedgeOnly(cause) || namesHidden(cause, family) {
		return nil
	}
	stated := []statedRoot{{a.incident.Root, cause.Rule},
		{cause.Root, cause.Rule}}
	if cause.Rival != nil {
		stated = append(stated, statedRoot{cause.Rival.Root,
			cause.Rival.Rule})
	}
	var wrong []string
	for _, s := range stated {
		id := s.id.String()
		if !owners.allows(id, allowed) && !proximate(s) &&
			!slices.Contains(wrong, id) {
			wrong = append(wrong, id)
		}
	}
	return wrong
}

// statedRoot is a root a message named and the rule that named it.
type statedRoot struct {
	id   inventory.EntityID
	rule string
}

// proximate reports a root that is the nearest cause by design.
func proximate(s statedRoot) bool {
	return proximateKinds[s.id.Kind] || proximateRules[s.rule]
}

// hedgeOnly reports a cause that is no finding: a workload that is
// its own cause, or a hedge between rivals no rule confirmed.
func hedgeOnly(c *rootcause.CauseRecord) bool {
	return c.Rule == explain.RuleSelf || c.Rule == "" && c.Rival != nil
}

// namesHidden reports a cause that says it could not see the kind the
// degradation hid (family "forbidden-<kind>"). In a watch gap every
// informer kind was stale, so a cause that names anything it could not
// see says so honestly.
func namesHidden(c *rootcause.CauseRecord, family string) bool {
	if family == watchGapFamily {
		return len(c.Unverified) > 0
	}
	kind, ok := strings.CutPrefix(family, forbiddenFamily)
	if !ok {
		return false
	}
	if kind == "events" {
		kind = string(kube.KindEvent)
	}
	want := rootcause.UnverifiedScope(inventory.EntityID{
		Kind: inventory.Kind(kind)})
	for _, u := range c.Unverified {
		if u == want || strings.HasPrefix(u, want+" in ") {
			return true
		}
	}
	return false
}

// hedgeFiltered is result without the decisions, messages and final
// incidents of causes that name what they could not see, for the
// must-not-blame check of a watch gap: such a cause is an honest hedge,
// as namesHidden judges it. Other families, and replays without a
// hedge, are returned as they are.
func hedgeFiltered(result replay.Result, family string) replay.Result {
	if family != watchGapFamily {
		return result
	}
	out := result
	out.Decisions, out.Messages, out.Times = nil, nil, nil
	for i, d := range result.Decisions {
		if !hedged(d.Incident) {
			out.Decisions = append(out.Decisions, d)
			out.Messages = append(out.Messages, result.Messages[i])
			out.Times = append(out.Times, result.Times[i])
		}
	}
	out.Carried = nil
	for _, c := range result.Carried {
		if !hedged(c.Decision.Incident) {
			out.Carried = append(out.Carried, c)
		}
	}
	out.Incidents = nil
	for _, p := range result.Incidents {
		if !hedged(p) {
			out.Incidents = append(out.Incidents, p)
		}
	}
	return out
}

// hedged reports an incident whose cause says what it could not see.
func hedged(p incident.Incident) bool {
	return p.Cause != nil && len(p.Cause.Unverified) > 0
}
