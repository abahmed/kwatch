package explain

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ModeStoreSays is a store whose own numbers show the state its callers
// are refused for: kube.StoreRound reads them.
const ModeStoreSays = ModeStoreRefuses + detection.Mode(".Says")

// storeWords are what a caller gets from a store in each state.
var storeWords = []struct {
	class kube.StoreClass
	line  *regexp.Regexp
}{
	{kube.StoreReadOnly, storeLine(failtext.StoreReadOnly)},
	{kube.StoreFull, storeLine(failtext.StoreFull)},
	{kube.StoreNoMemory, storeLine(failtext.StoreNoMemory)},
	{kube.StoreCannotSave, storeLine(failtext.StoreCannotSave)},
	{kube.StoreReplicaCut, storeLine(failtext.StoreReplicaCut)},
	{kube.StoreBlocksPublish, storeLine(failtext.StoreBlocksPublish)},
	{kube.StoreFewReplicas, storeLine(failtext.StoreFewReplicas)},
	{kube.StoreNoLeader, storeLine(failtext.StoreNoLeader)},
}

func storeLine(words string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + words)
}

// refusedFor is the state of a store that the caller's own words name.
func (v *view) refusedFor(
	id, pod inventory.EntityID,
) (kube.StoreClass, bool) {
	var texts []string
	for _, f := range v.s.Findings[id] {
		if f.Mode == detection.ModeLogCallFailing {
			texts = append(texts, v.evidenceTexts(f)...)
		}
	}
	for _, f := range v.unitFindingsIn(pod, stalledFailures) {
		texts = append(texts, v.callTexts(f)...)
	}
	for _, text := range texts {
		for _, w := range storeWords {
			if w.line.MatchString(text) {
				return w.class, true
			}
		}
	}
	return "", false
}

// statedStore is a store whose numbers show a state, and in which words.
type statedStore struct {
	workload inventory.EntityID
	says     string
}

// storeInState is the one store the failing caller id depends on that is
// in the state the caller's words name, and that was before the caller
// failed. A caller whose configuration names no Service is matched with
// the only such store of its namespace; one that names others is not.
func (v *view) storeInState(
	id inventory.EntityID,
) (statedStore, bool) {
	pod, ok := v.unitOf(id)
	if !ok {
		if pod, ok = v.loggedCaller(id); !ok {
			return statedStore{}, false
		}
	}
	class, ok := v.refusedFor(id, pod)
	if !ok {
		return statedStore{}, false
	}
	started := v.earliestSince([]inventory.EntityID{id})
	if unit := v.unitStart(pod); unit.ok {
		started = started.earlier(unit.t)
	}
	found := map[inventory.EntityID]string{}
	for _, store := range v.storesOf(pod) {
		says := v.stateOf(store, class, started)
		owner := rootcause.TopOwner(v.s.Model, store)
		if says != "" && owner != rootcause.TopOwner(v.s.Model, pod) {
			found[owner] = says
		}
	}
	if len(found) != 1 {
		return statedStore{}, false
	}
	var store statedStore
	for owner, says := range found {
		store = statedStore{owner, says}
	}
	return store, true
}

// storesOf are the pods a caller may keep its data in: those behind the
// Services it calls, or its namespace's when it names none. A Service it
// names that kwatch does not see (its kind may not be readable) leaves
// open which store that is.
func (v *view) storesOf(pod inventory.EntityID) []inventory.EntityID {
	edges := v.callEdges(pod)
	entity, _ := v.s.Model.Entity(pod)
	if len(edges) == 0 && len(kube.ServiceCalls(entity)) == 0 {
		return v.s.Model.EntitiesIn(kube.KindPod, pod.Namespace)
	}
	var out []inventory.EntityID
	for _, edge := range edges {
		out = append(out, sortedKeys(v.selected(edge.service))...)
	}
	return out
}

// stateOf is what the store's numbers say for class, or "" when it is
// not in that state or got there after the caller failed.
func (v *view) stateOf(
	store inventory.EntityID, class kube.StoreClass, started timeValue,
) string {
	for _, state := range kube.StoreStates(v.s.Model.Notes(store,
		v.s.Now.Add(-refusalStands))) {
		if state.Class == class && (!started.ok ||
			!state.Clear.After(started.t)) {
			return state.Says
		}
	}
	return ""
}

// storeSays is the state the blamed store reports, for the message.
func (s Snapshot) storeSays(c Cause) string {
	v := newView(s)
	for _, effect := range c.Covers {
		if store, ok := v.storeInState(effect); ok &&
			store.workload == c.Root {
			return store.says
		}
	}
	return ""
}
