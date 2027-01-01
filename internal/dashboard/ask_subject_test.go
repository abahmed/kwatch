package dashboard

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Every cluster has the Service default/kubernetes, so the word names the
// platform, not that Service.
func TestKubernetesIsNotAWorkload(t *testing.T) {
	n := askNames{workloads: map[string][]inventory.EntityID{},
		spaces: map[string]string{"default": "default"}}
	n.add(inventory.EntityID{Kind: kube.KindService, Namespace: "default",
		Name: "kubernetes"}, func(string) bool { return true })
	a, _ := n.subjectOf("i dont know kubernetes, is it broken",
		func(string) bool { return true })
	if a.name != "" {
		t.Errorf("read as %q", a.label())
	}
}

// The model knows the word kwatch: it is what tells "update kwatch" from
// the update of a workload.
func TestTheModelSeesTheNameKwatch(t *testing.T) {
	id := inventory.EntityID{Kind: kube.KindDeployment, Namespace: "kwatch",
		Name: "kwatch"}
	n := askNames{workloads: map[string][]inventory.EntityID{"kwatch": {id}},
		spaces: map[string]string{"kwatch": "kwatch"}}
	if got := n.kindOfWord(askSubject{})("kwatch"); got != "" {
		t.Errorf("kwatch is read as a %s", got)
	}
}
