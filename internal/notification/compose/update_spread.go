package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// spreadSentences say what newly fails, one sentence per condition,
// led by the incident's subject: "service-b in shop is now also
// affecting service-b-api and cart: they have not been ready for three
// minutes." A cause that now shows its own condition is not spreading:
// "API service m now reports …". Nor is an app the last message told
// fails (told): its new state is said of it (toldSpreadSentence).
func spreadSentences(
	f caseFacts, spread []detection.Finding, told toldState,
) []sentence {
	home := leadSubject(f)
	spread = slices.DeleteFunc(slices.Clone(spread),
		func(s detection.Finding) bool {
			return partOfRoot(f, s.Entity) || partOfPlace(f, s.Entity) ||
				partOfNodes(f, s.Entity) || f.p.OnlyFronts(s.Entity)
		})
	var order []string
	byState := map[string][]inventory.EntityID{}
	var out []sentence
	// named records that a sentence already led with the subject, so
	// the spreading sentence says "It" instead of naming it again.
	named := false
	for _, s := range spread {
		state := predicate(s.Entity, s.Summary)
		if s.Entity == f.p.Root || (f.p.Cause != nil &&
			s.Entity == f.p.Cause.Root) {
			out = append(out, sentence{part: partLead,
				text: endSentence(capitalName(s.Entity,
					f.leadName(s.Entity)+" "+nowState(state)))})
			named = named || f.leadName(s.Entity) == f.leadName(home)
			continue
		}
		// A GitOps object that applied the lead restates it.
		if home.Group == "" && kube.IsApplier(s.Entity) {
			continue
		}
		if s.Entity == home {
			// The lead's own subject is not spreading to itself.
			continue
		}
		if _, seen := byState[state]; !seen {
			order = append(order, state)
		}
		byState[state] = append(byState[state], s.Entity)
	}
	return append(out, spreadGroupSentences(f, home, named,
		spreadGroups(f, order, byState), toldApps(f, told))...)
}

// spreadGroup is a set of workloads and the states they are in.
type spreadGroup struct {
	ids    []inventory.EntityID
	states []string
}

// spreadGroups collects what newly fails by the workloads it touches: a
// workload that is both without replicas and Pending is one group with
// two states, not two sentences that name it twice.
func spreadGroups(
	f caseFacts, order []string, byState map[string][]inventory.EntityID,
) []spreadGroup {
	var groups []spreadGroup
	for _, state := range order {
		ids := workloadsOf(f, byState[state])
		merged := false
		for i := range groups {
			if slices.Equal(groups[i].ids, ids) {
				groups[i].states = append(groups[i].states, state)
				merged = true
			}
		}
		if !merged {
			groups = append(groups, spreadGroup{ids: ids,
				states: []string{state}})
		}
	}
	return groups
}

// spreadGroupSentences say what each group of workloads is spreading
// to, led by the incident's subject: "service-b in shop is now also
// affecting cart and search: they have not been ready for three
// minutes." An app the thread was told fails is not spreading: the
// subject is still affecting it, and its new state is said of it
// (spreadText).
func spreadGroupSentences(
	f caseFacts, home inventory.EntityID, named bool, groups []spreadGroup,
	told map[inventory.EntityID]bool,
) []sentence {
	homeName, _ := f.subjectName(home)
	var out []sentence
	afterStill := false
	for i, g := range groups {
		text, ok := lastRunSentence(home, homeName, named || i > 0, g)
		if !ok {
			text, ok = removalSpread(f, home, i == 0, g)
		}
		if ok {
			afterStill = false
		} else {
			chain := alsoChain{named: named || i > 0,
				later: i > 0 && !afterStill}
			text, afterStill = spreadText(f, home, chain, g, told)
		}
		out = append(out, sentence{part: partLead, text: text})
	}
	return out
}

// spreadText is the sentence of a group of apps that newly fail, and
// whether only apps the thread was told fail are in it. Apps never told
// are the failure spreading (alsoSentence); apps told before are still
// affected (stillSentence). A group of both names what it spreads to,
// then says the state of all of them once: "kube-proxy is now also
// affecting service-a: api, worker and service-a now have 2 of 3
// replicas ready."
func spreadText(
	f caseFacts, home inventory.EntityID, chain alsoChain, g spreadGroup,
	told map[inventory.EntityID]bool,
) (string, bool) {
	known, fresh := splitTold(g.ids, told)
	switch {
	case len(known) == 0:
		return alsoSentence(f, home, chain, fresh, g.states), false
	case len(fresh) == 0:
		return stillSentence(f, home, chain.named || chain.later, known,
			g.states), true
	}
	return endSentence(alsoLead(f, home, chain) +
		nameList(home, fresh) + ": " + nameList(home, g.ids) + " " +
		nowStates(g.states, len(g.ids) > 1)), false
}

// alsoChain says how a spreading sentence follows the ones before it:
// named, the subject was just named ("It is now also affecting");
// later, another spreading sentence came first ("It is also
// affecting"). Neither names the subject: "service-b in shop is now
// also affecting".
type alsoChain struct{ named, later bool }

// alsoLead opens a spreading sentence as chain says.
func alsoLead(f caseFacts, home inventory.EntityID, chain alsoChain) string {
	homeName, many := f.subjectName(home)
	switch {
	case chain.later:
		return pronoun(many) + " " + beWord(many) + " also affecting "
	case chain.named:
		return pronoun(many) + " " + beWord(many) + " now also affecting "
	}
	return capitalName(home, homeName+" "+beWord(many)+
		" now also affecting ")
}

// alsoSentence says that the subject is now also affecting ids, which
// are in states: "service-b in shop is now also affecting cart and
// search: they have not been ready for three minutes."
func alsoSentence(
	f caseFacts, home inventory.EntityID, chain alsoChain,
	ids []inventory.EntityID, states []string,
) string {
	text := alsoLead(f, home, chain) + nameList(home, ids) + ": "
	said := make([]string, 0, len(states))
	for _, state := range states {
		if len(ids) > 1 {
			state = pluralPredicate(state)
		}
		said = append(said, state)
	}
	subject := "it "
	if len(ids) > 1 {
		subject = "they "
	}
	return endSentence(text + subject + strings.Join(said, " and "))
}

// partOfPlace reports a node of the zone or pool that fails as a whole:
// the place already says it, so the node is not news of its own.
func partOfPlace(f caseFacts, id inventory.EntityID) bool {
	return leadIsGroup(f) && id.Kind == kube.KindNode
}

// partOfNodes reports a node of a grouped node outage: the lead already
// names it, so it is not spreading to itself.
func partOfNodes(f caseFacts, id inventory.EntityID) bool {
	return leadIsNodes(f) && id.Kind == kube.KindNode
}

// beWord is "is" for one subject and "are" for several.
func beWord(many bool) string {
	if many {
		return "are"
	}
	return "is"
}

// pronoun is "It" for one subject and "They" for several.
func pronoun(many bool) string {
	if many {
		return "They"
	}
	return "It"
}

// partOfRoot reports a pod or container that belongs to the incident's
// own root: a container of the root pod, a pod of the root workload, or
// a pod of a run of the root CronJob. The root failing through its parts
// is the root failing, not spreading.
func partOfRoot(f caseFacts, id inventory.EntityID) bool {
	root := f.p.Root
	switch id.Kind {
	case kube.KindContainer:
		pod, _ := splitContainer(id.Name)
		if root.Kind == kube.KindPod && root.Namespace == id.Namespace &&
			root.Name == pod {
			return true
		}
		id = inventory.CoreID(kube.KindPod, id.Namespace, pod)
		fallthrough
	case kube.KindPod:
		if runPodOf(root, id) {
			return true
		}
		owner, ok := ownerIn(append([]inventory.EntityID{root},
			f.p.Impact...), id)
		return ok && owner == root
	}
	return false
}
