package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// archReplacements replace the pods removedNodeCase ran on n1 with pods
// on n2 that crash with "exec format error": their image is not built
// for n2's CPU. It returns the replacements' containers.
func archReplacements(
	f *fixture, pods []inventory.EntityID,
) []inventory.EntityID {
	var out []inventory.EntityID
	for i, pod := range pods {
		f.changes[pod] = append(f.changes[pod], inventory.Change{
			Entity: pod, At: t0.Add(time.Minute), Deleted: true})
		replacement := inventory.CoreID(kube.KindPod, "shop",
			pod.Name+"-new")
		container := containerOf(replacement)
		f.add(replacement, container)
		f.relate(container, inventory.PartOf, replacement)
		f.relate(replacement, inventory.OwnedBy, inventory.CoreID(
			kube.KindReplicaSet, "shop", []string{"api", "service-a"}[i]+"-1"))
		f.relate(replacement, inventory.RunsOn,
			inventory.CoreID(kube.KindNode, "", "n2"))
		f.findings[container] = []detection.Finding{{
			Entity: container, Reason: "CrashLoopBackOff",
			Mode: detection.ModeCrashLoop, Health: failingH,
			Since: t0.Add(3 * time.Minute),
			Evidence: []detection.Evidence{
				{Label: detection.EvidenceError,
					Value: "exec /app: exec format error"},
				{Label: detection.EvidenceArchNode,
					Value: "arm64 node n2"}}}}
		out = append(out, container)
	}
	return out
}

// Pods that ran fine on a node a scale-down removed, and whose
// replacements crash on a node of another CPU, were broken by the
// removal: it took away the only nodes of the CPU their image is built
// for. The removed node outranks the image's own CPU fault.
func TestRemovedNodeOutranksArchForPodsThatRanThere(t *testing.T) {
	f := newFixture(t)
	containers := archReplacements(f, removedNodeCase(f, true))

	c, ok := f.explain().CauseOf(containers[0])

	if !ok || c.Root != inventory.CoreID(kube.KindNode, "", "n1") ||
		c.Row != RuleNodeRemovedArch {
		t.Fatalf("cause = %s %s, want node//n1 %s", c.Root, c.Row,
			RuleNodeRemovedArch)
	}
}

// A pod with no predecessor on a removed node keeps its own CPU fault.
func TestArchFaultStandsWithoutARemovedNode(t *testing.T) {
	f := newFixture(t)
	f.nodes("zone-a", "n1", "n2")
	pod := f.workload("shop", "api", 1,
		inventory.CoreID(kube.KindNode, "", "n2"))[0]
	f.findings[containerOf(pod)] = []detection.Finding{{
		Entity: containerOf(pod), Reason: "CrashLoopBackOff",
		Mode: detection.ModeCrashLoop, Health: failingH,
		Since: t0.Add(3 * time.Minute),
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceError,
				Value: "exec /app: exec format error"},
			{Label: detection.EvidenceArchNode, Value: "arm64 node n2"}}}}

	c, _ := f.explain().CauseOf(containerOf(pod))

	if c.Root.Kind == kube.KindNode {
		t.Fatalf("cause = %s %s, want no node", c.Root, c.Row)
	}
}

// A removed node of the very CPU the replacements crash on took no CPU
// of theirs away: the image could not run there either. The workload
// keeps its own CPU fault, however close the removal.
func TestRemovedNodeOfTheSameCPUExplainsNoArchFault(t *testing.T) {
	f := newFixture(t)
	nodes := f.nodes("zone-a", "n1", "n2")
	pods := []inventory.EntityID{
		f.workload("shop", "api", 1, nodes[0])[0],
		f.workload("shop", "service-a", 1, nodes[0])[0],
	}
	f.model.Apply(inventory.Observation{Kind: inventory.Gone,
		Entity: nodes[0], Source: "test", At: t0.Add(time.Minute),
		Attributes: map[string]inventory.Value{
			kube.AttrNodeArch: inventory.Text("arm64")}})
	for _, pod := range pods {
		f.model.Apply(inventory.Observation{Kind: inventory.Gone,
			Entity: pod, Source: "test", At: t0.Add(time.Minute)})
	}
	f.changes[nodes[0]] = append(f.changes[nodes[0]], inventory.Change{
		Entity: nodes[0], At: t0.Add(time.Minute), Deleted: true})
	containers := archReplacements(f, pods)

	c, _ := f.explain().CauseOf(containers[0])

	if c.Root.Kind == kube.KindNode {
		t.Fatalf("cause = %s %s, want no node", c.Root, c.Row)
	}
}

// restoredRemovedArchCase is a removal read back after a restart: n1 is
// gone and its tombstone names the owners that had pods on it, but the
// pods that ran there are not known any more. The api pod crashes with
// "exec format error" on n2.
func restoredRemovedArchCase(
	f *fixture, hosted string,
) inventory.EntityID {
	nodes := f.nodes("zone-a", "n1", "n2")
	f.model.Apply(inventory.Observation{Kind: inventory.Gone,
		Entity: nodes[0], Source: "test", At: t0.Add(time.Minute),
		Attributes: map[string]inventory.Value{
			kube.AttrNodeArch:   inventory.Text("amd64"),
			kube.AttrNodeHosted: inventory.Text(hosted)}})
	f.changes[nodes[0]] = append(f.changes[nodes[0]], inventory.Change{
		Entity: nodes[0], At: t0.Add(time.Minute), Deleted: true})
	pod := inventory.CoreID(kube.KindPod, "shop", "api-new")
	container := containerOf(pod)
	f.add(pod, container)
	f.relate(container, inventory.PartOf, pod)
	f.relate(pod, inventory.OwnedBy,
		inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"))
	f.relate(pod, inventory.RunsOn, nodes[1])
	f.findings[container] = []detection.Finding{{
		Entity: container, Reason: "CrashLoopBackOff",
		Mode: detection.ModeCrashLoop, Health: failingH,
		Since: t0.Add(3 * time.Minute),
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceError,
				Value: "exec /app: exec format error"},
			{Label: detection.EvidenceArchNode,
				Value: "arm64 node n2"}}}}
	return container
}

// A removal whose pods are forgotten is still the cause when the
// node's tombstone names the owner of the failing pod.
func TestRemovedNodeNamedByItsTombstoneOutranksArchFault(t *testing.T) {
	f := newFixture(t)
	container := restoredRemovedArchCase(f, inventory.CoreID(
		kube.KindReplicaSet, "shop", "api-1").String())

	c, ok := f.explain().CauseOf(container)

	if !ok || c.Root != inventory.CoreID(kube.KindNode, "", "n1") ||
		c.Row != RuleNodeRemovedArch {
		t.Fatalf("cause = %s %s, want node//n1 %s", c.Root, c.Row,
			RuleNodeRemovedArch)
	}
}

// A tombstone that names only other owners ties the removal to no pod
// of this workload: it keeps its own CPU fault.
func TestRemovedNodeNamingOtherOwnersExplainsNothing(t *testing.T) {
	f := newFixture(t)
	container := restoredRemovedArchCase(f, inventory.CoreID(
		kube.KindReplicaSet, "shop", "worker-1").String())

	c, _ := f.explain().CauseOf(container)

	if c.Root.Kind == kube.KindNode {
		t.Fatalf("cause = %s %s, want no node", c.Root, c.Row)
	}
}
