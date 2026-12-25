package kube

import "github.com/abahmed/kwatch/internal/inventory"

// Tools that add nodes and pods. When one cannot, pods wait for a node or a
// workload keeps the size it has, and the tool's object says why.

// nodeClasses are the node classes kwatch reads: the API group and the kind
// of each provider of Karpenter.
var nodeClasses = []struct {
	group string
	kind  inventory.Kind
}{
	{"karpenter.k8s.aws", "ec2nodeclass"},
	{"karpenter.azure.com", "aksnodeclass"},
}

// karpenter makes nodes: a NodePool says which, a NodeClaim is one it is
// making, and both name the node class with the cloud's settings (its
// subnets, its machine image). A class that is not ready stops every pool
// that names it.
var karpenter = Tool{
	Name: "Karpenter", Group: "karpenter.sh",
	Reports: []inventory.Kind{"nodepool", "nodeclaim"},
	// The official chart labels its pods app.kubernetes.io/name karpenter.
	Controllers: []string{"karpenter"},
	Uses: append(
		nodeClassUses("nodepool", "template", "spec", "nodeClassRef"),
		nodeClassUses("nodeclaim", "nodeClassRef")...),
}

// nodeClassUses are the uses of a kind whose spec names its node class at
// path, one per cloud.
func nodeClassUses(kind inventory.Kind, path ...string) []Use {
	at := func(field string) []string {
		return append(append([]string(nil), path...), field)
	}
	var out []Use
	for _, class := range nodeClasses {
		out = append(out, Use{Kind: kind, Name: at("name"),
			KindAt: at("kind"), Group: class.group, GroupAt: at("group"),
			Targets: []inventory.Kind{class.kind}})
	}
	return out
}

// keda scales workloads by events: a ScaledObject whose trigger cannot be
// read says so in its conditions, and the workload stops being scaled.
var keda = Tool{
	Name: "KEDA", Group: "keda.sh",
	Reports: []inventory.Kind{"scaledobject", "scaledjob"},
	// The official chart labels its operator pods
	// app.kubernetes.io/part-of keda-operator.
	Controllers: []string{"keda-operator"},
	Queues:      &kedaQueues,
}
