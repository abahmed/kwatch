package explain

import (
	"regexp"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// ModeStoreRefuses is a store whose own probe is refused with the words
// its callers fail with, such as "Too many connections".
const ModeStoreRefuses detection.Mode = "StoreRefuses"

// storeRefusesRow blames the store its own probe convicts. The callers
// often name no address: the driver prints the server's answer only.
// Why the prior: both sides write the same refusal at the same time.
var storeRefusesRow = Row{
	Name: RuleStoreRefuses,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeStoreRefuses}},
	Link:   LinkBacks,
	Effect: podSide(stalledFailures...),
	Prior:  0.8,
}

// storeSaysRow blames the same store for a workload that stays Ready and
// only logs the calls it turned away.
var storeSaysRow = Row{
	Name: RuleStoreRefuses,
	Cause: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: []detection.Mode{ModeStoreSays}},
	Link: LinkBacks,
	Effect: Side{Group: AnyGroup, Kind: AnyKind,
		Modes: loggedCalls},
	Prior: 0.8,
}

// refusalStands is how long after its last refused probe a store still
// counts as refusing.
const refusalStands = 10 * time.Minute

var storeRefusal = regexp.MustCompile(`(?i)` + failtext.StoreRefuses)

func refusalIn(text string) string {
	return strings.ToLower(storeRefusal.FindString(text))
}

// refusalKey is one refusal said in one namespace.
type refusalKey struct{ namespace, words string }

// storeRefusing is the workload of the pod's namespace whose own probe
// is refused with the words the pod fails with. Two of them leave it
// open which one the pod calls: none is named.
func (v *view) storeRefusing(
	id inventory.EntityID,
) (inventory.EntityID, bool) {
	if store, ok := v.storeInState(id); ok {
		return store.workload, true
	}
	pod, ok := v.unitOf(id)
	if !ok {
		return inventory.EntityID{}, false
	}
	words := ""
	for _, f := range v.unitFindingsIn(pod, stalledFailures) {
		for _, text := range v.callTexts(f) {
			if words = refusalIn(text); words != "" {
				break
			}
		}
	}
	if words == "" {
		return inventory.EntityID{}, false
	}
	stores := v.refusingStores()[refusalKey{pod.Namespace, words}]
	if len(stores) != 1 || stores[0] == rootcause.TopOwner(v.s.Model, pod) {
		return inventory.EntityID{}, false
	}
	return stores[0], true
}

// refusingStores indexes, once per solve, the workloads whose pods' own
// probes are refused, by namespace and words.
func (v *view) refusingStores() map[refusalKey][]inventory.EntityID {
	if v.refusing != nil {
		return v.refusing
	}
	v.refusing = map[refusalKey][]inventory.EntityID{}
	pods := v.s.Model.Entities(kube.KindPod)
	sortIDs(pods)
	seen := map[refusalKey]map[inventory.EntityID]bool{}
	for _, pod := range pods {
		for _, note := range v.s.Model.Notes(pod,
			v.s.Now.Add(-refusalStands)) {
			words := refusalIn(note.Message)
			if note.Reason != "Unhealthy" || words == "" {
				continue
			}
			key := refusalKey{pod.Namespace, words}
			owner := rootcause.TopOwner(v.s.Model, pod)
			if seen[key] == nil {
				seen[key] = map[inventory.EntityID]bool{}
			}
			if !seen[key][owner] {
				seen[key][owner] = true
				v.refusing[key] = append(v.refusing[key], owner)
			}
		}
	}
	return v.refusing
}

// storeRefusesHops lead from a failing pod to the store that refuses it.
func (v *view) storeRefusesHops(id inventory.EntityID) []hop {
	if _, logs := v.loggedCaller(id); !logs &&
		(id.Kind != kube.KindPod || !v.unitGate(id)) {
		return nil
	}
	if store, ok := v.storeRefusing(id); ok {
		return hopsTo(LinkBacks, store)
	}
	return nil
}

func (v *view) storeRefusesModes(
	id, effect inventory.EntityID, link LinkType,
) []modeHealth {
	if link != LinkBacks {
		return nil
	}
	if store, ok := v.storeInState(effect); ok && store.workload == id {
		return pseudoFailing(ModeStoreSays)
	}
	if store, ok := v.storeRefusing(effect); ok && store == id {
		return pseudoFailing(ModeStoreRefuses)
	}
	return nil
}

// refusalSaid is the refusal the blamed store's own probe got, as the
// store wrote it: "Too many connections".
func (s Snapshot) refusalSaid(c Cause) string {
	if c.Row != RuleStoreRefuses || s.Model == nil {
		return ""
	}
	if c.Mode == ModeStoreSays {
		return s.storeSays(c)
	}
	pods := s.Model.Entities(kube.KindPod)
	sortIDs(pods)
	for _, pod := range pods {
		if rootcause.TopOwner(s.Model, pod) != c.Root {
			continue
		}
		for _, note := range s.Model.Notes(pod, s.Now.Add(-refusalStands)) {
			if note.Reason != "Unhealthy" {
				continue
			}
			if said := storeRefusal.FindString(note.Message); said != "" {
				return said
			}
		}
	}
	return ""
}
