package compose

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// toldApps are the objects the last message told fail, named as the
// spreading sentences name them: a told pod or container also by its
// workload (workloadsOf), and a told container also by its pod. Such an
// app is no news as an app the failure reaches; only its new state is.
func toldApps(f caseFacts, told toldState) map[inventory.EntityID]bool {
	out := map[inventory.EntityID]bool{}
	for id := range told {
		out[id] = true
		for _, app := range workloadsOf(f, []inventory.EntityID{id}) {
			out[app] = true
		}
		if id.Kind == kube.KindContainer {
			pod, _ := splitContainer(id.Name)
			out[inventory.CoreID(kube.KindPod, id.Namespace, pod)] = true
		}
	}
	return out
}

// splitTold separates the apps the thread was told fail from those it
// hears of for the first time, each in order.
func splitTold(
	ids []inventory.EntityID, told map[inventory.EntityID]bool,
) (known, fresh []inventory.EntityID) {
	for _, id := range ids {
		if told[id] {
			known = append(known, id)
		} else {
			fresh = append(fresh, id)
		}
	}
	return known, fresh
}

// stillSentence says that the subject still affects apps the thread
// was told fail, and their new state: "Nodes n1–n4 (prod-eu-1) are
// still affecting cart and orders in shop: they now have 1 of 5
// replicas ready." Named, the subject was just named and is "It".
func stillSentence(
	f caseFacts, home inventory.EntityID, named bool,
	ids []inventory.EntityID, states []string,
) string {
	homeName, many := f.subjectName(home)
	lead := capitalName(home, homeName+" "+beWord(many)+
		" still affecting ")
	if named {
		lead = pronoun(many) + " " + beWord(many) + " still affecting "
	}
	subject := "it "
	if len(ids) > 1 {
		subject = "they "
	}
	return endSentence(lead + nameList(home, ids) + ": " + subject +
		nowStates(states, len(ids) > 1))
}
