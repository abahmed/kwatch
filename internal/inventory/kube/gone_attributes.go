package kube

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrNodeArch is the CPU architecture (the kubernetes.io/arch label) a
// deleted node hands over with its deletion. A present node keeps it
// among its labels (AttrNodeLabels).
const AttrNodeArch = "node.arch"

// AttrNodeHosted is the owners (such as ReplicaSets), as entity keys
// separated by spaces, of the pods that ran on a node when it was
// deleted. The pipeline adds it to the persisted tombstone, so after a
// restart the engine still knows which workloads the removal took pods
// from.
const AttrNodeHosted = "node.hosted"

// nodeArchLabel is the well-known node label naming its CPU
// architecture.
const nodeArchLabel = "kubernetes.io/arch"

// goneAttributes are the attributes a deletion hands over with the Gone
// observation, so they stay readable on the tombstone; a deleted object
// has no attributes left to read. A built-in RBAC binding hands who it
// bound: the root-cause engine tells a deleted binding of the failing
// account from one of another account by it. A node hands its CPU
// architecture: the engine tells by it whether its removal can be why
// pods moved to nodes their image is not built for.
func goneAttributes(desc Description) map[string]inventory.Value {
	id := desc.ID
	if id.Group != "" {
		return nil
	}
	if id.Kind == KindNode {
		return goneNodeAttributes(desc)
	}
	if id.Kind != KindRoleBinding && id.Kind != KindClusterRoleBinding {
		return nil
	}
	var out map[string]inventory.Value
	for _, name := range []string{AttrRBACRole, AttrRBACAccounts} {
		if value, ok := desc.Attributes[name]; ok {
			if out == nil {
				out = map[string]inventory.Value{}
			}
			out[name] = value
		}
	}
	return out
}

// goneNodeAttributes hands over a node's CPU architecture, nil when its
// labels do not name one.
func goneNodeAttributes(desc Description) map[string]inventory.Value {
	labels := ParseLabels(desc.Attributes[AttrNodeLabels].AsText())
	arch := strings.TrimSpace(labels[nodeArchLabel])
	if arch == "" {
		return nil
	}
	return map[string]inventory.Value{AttrNodeArch: inventory.Text(arch)}
}
