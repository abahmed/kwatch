package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func nodeServer(t *testing.T, pressure string) *Server {
	s := askServer(t, rulesOnly())
	tm := askModel(t)
	for _, n := range []struct {
		name, pod   string
		memory, cpu float64
	}{{"node-1", "web-1-x", 1 << 30, 500}, {"node-2", "api-1-x", 6 << 30, 1000}} {
		node := inventory.CoreID(kube.KindNode, "", n.name)
		attrs := map[string]inventory.Value{
			kube.ConditionKey("Ready"): inventory.Text("True"),
			kube.AttrMemoryAllocatable: inventory.Number(8 << 30),
			kube.AttrCPUAllocatable:    inventory.Number(4000)}
		if n.name == pressure {
			attrs[kube.ConditionKey("MemoryPressure")] = inventory.Text("True")
		}
		tm.observe(node, attrs)
		pod := inventory.CoreID(kube.KindPod, "shop", n.pod)
		c := inventory.CoreID(kube.KindContainer, "shop", n.pod+"/app")
		tm.relate(pod, inventory.RunsOn, node)
		tm.relate(c, inventory.PartOf, pod)
		tm.observe(c, map[string]inventory.Value{
			kube.AttrMemoryWorking: inventory.Number(n.memory),
			kube.AttrCPUUsageMilli: inventory.Number(n.cpu)})
	}
	s.SetModel(tm.m)
	return s
}

func TestAskAboutNodes(t *testing.T) {
	s := nodeServer(t, "")
	for q, want := range map[string]string{
		"how many nodes do we have?": "The cluster has 2 nodes, 2 ready.",
		"are all nodes ready":        "All 2 nodes are ready: node-1; node-2.",
		"which nodes are under pressure": "No node reports pressure. The " +
			"fullest is node-2: memory 6.0 GiB of 8.0 GiB (75%), CPU ",
		"node memory": "Used by pods on node-2: memory 6.0 GiB of 8.0 " +
			"GiB (75%); node-1: memory 1.0 GiB of 8.0 GiB (12%).",
		"cpu of node-1":     "Used by pods on node-1: CPU ",
		"is node-1 healthy": "Node node-1 is ready, with 1 pod.",
	} {
		got := askQuestion(t, s, q)
		if !got.Sure || !strings.HasPrefix(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
	got := askQuestion(t, nodeServer(t, "node-1"), "any node overloaded?")
	if got.Answer != "node node-1 is short of memory." {
		t.Errorf("under pressure: %q", got.Answer)
	}
	if got := askQuestion(t, s, "how do i drain a node"); strings.Contains(
		got.Answer, "ready") {
		t.Errorf("an order: %q", got.Answer)
	}
}
