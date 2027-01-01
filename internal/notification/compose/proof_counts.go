package compose

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// causeProofWords word one proof of the case's cause.
func causeProofWords(f caseFacts, p rootcause.Proof) string {
	if text, ok := countedProofWords(f, p); ok {
		return text
	}
	return proofWords(p)
}

// countedProofWords word the proofs that count what fails behind the
// cause, by what was counted. explain counts as dependents the pods that
// use the cause, or the nodes of a zone or node pool; as workloads, the
// top owners of the failures, which can be nodes, webhooks or
// Certificates. "Apps" is said only of apps.
func countedProofWords(f caseFacts, p rootcause.Proof) (string, bool) {
	switch p.Code {
	case rootcause.ProofDependentsFail:
		return dependentWords(f.p.Cause.Root.Kind, p.Count, p.Total), true
	case rootcause.ProofWorkloadsMeet:
		return meetWords(p.Count, failingApps(f)), true
	}
	return "", false
}

// dependentWords writes "the one app that uses it is failing", "every
// app that uses it is failing" or, for a share, what was counted: "two
// of the three pods that use it are failing", "two of its three pods are
// failing" for a workload, "two of the three pods on it are failing" for
// a node. The dependents of a zone or node pool are its nodes: "every
// node in it is failing".
func dependentWords(root inventory.Kind, n, of int) string {
	if root == kube.KindZone || root == kube.KindNodePool {
		switch {
		case of == 1 && n == 1:
			return "the one node in it is failing"
		case n == of:
			return "every node in it is failing"
		}
		return shareWords(n, "the "+numberWord(of)+" nodes in it")
	}
	switch {
	case of == 1 && n == 1:
		return "the one app that uses it is failing"
	case n == of:
		return "every app that uses it is failing"
	case root == kube.KindNode:
		return shareWords(n, "the "+numberWord(of)+" pods on it")
	case incident.IsApplicationKind(root) && root != kube.KindPod &&
		root != kube.KindContainer:
		return shareWords(n, "its "+numberWord(of)+" pods")
	}
	return shareWords(n, "the "+numberWord(of)+" pods that use it")
}

// shareWords writes "two of the three pods that use it are failing".
func shareWords(n int, of string) string {
	return numberWord(n) + " of " + of + " " + verb(n, "is", "are") +
		" failing"
}

// meetWords writes "all three failing apps use it" when what failed is
// apps, the root's own among them, or else "all three failing objects
// have it in common".
func meetWords(n int, apps failedApps) string {
	all := "all " + numberWord(n)
	if n == 2 {
		all = "both"
	}
	root := 0
	if apps.rootToo {
		root = 1
	}
	if apps.users == n || (apps.users >= 0 && apps.users+root == n) {
		return all + " failing apps use it"
	}
	return all + " failing objects have it in common"
}

// failedApps is what the failing members run under: the number of apps
// that use the cause's root (-1 when one of them is no app: a node, a
// webhook, a Certificate), and whether the root, an app, fails too.
type failedApps struct {
	users   int
	rootToo bool
}

// failingApps reads the failing members as apps. A pod or container
// whose workload is not known counts as its pod. A Service fails with
// the pods it sends to: it adds no app.
func failingApps(f caseFacts) failedApps {
	root := f.p.Cause.Root
	var out failedApps
	apps := map[inventory.EntityID]bool{}
	for _, m := range failing(f.members) {
		switch {
		case m.Entity.Kind == kube.KindService:
			continue
		case f.owns(root, m.Entity):
			out.rootToo = incident.IsApplicationKind(root.Kind)
			continue
		}
		id := appOf(f, m.Entity)
		if !incident.IsApplicationKind(id.Kind) {
			return failedApps{users: -1}
		}
		apps[id] = true
	}
	out.users = len(apps)
	return out
}

// appOf is the workload that runs a pod or container, else the pod of a
// container, else id itself.
func appOf(f caseFacts, id inventory.EntityID) inventory.EntityID {
	if owner, ok := ownerIn(f.p.Impact, id); ok {
		return owner
	}
	if id.Kind == kube.KindContainer {
		pod, _ := splitContainer(id.Name)
		return inventory.CoreID(kube.KindPod, id.Namespace, pod)
	}
	return id
}
