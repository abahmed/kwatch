package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

var (
	volumeWords = question.Words(`\b(?:volumes?|pvcs?)\b`)
	// withoutWords ask which workloads lack a guard.
	withoutWords = question.Words(`\b(?:no|not have|have ?n.?t|` +
		`without|missing|lack\w*)\b.*\b(?:limits?|requests?|` +
		`network ?polic(?:y|ies)|pdbs?|disruption budgets?)\b`)
)

// guards are what a workload can lack.
var guards = []struct {
	words *question.Pattern
	name  string
	lacks func(inventory.Reader, []inventory.EntityID) bool
}{
	{question.Words(`\bnetwork ?polic`), "network policy",
		unselected(kube.KindNetworkPolicy)},
	{question.Words(`\bpdb|\bdisruption`), "disruption budget",
		unselected(kube.KindPDB)},
	{question.Words(`\bcpu\b.*\blimit`), "CPU limit",
		unset(kube.AttrCPULimit)},
	{question.Words(`\bcpu\b.*\brequest`), "CPU request",
		unset(kube.AttrCPUReq)},
	{question.Words(`\brequest`), "memory request",
		unset(kube.AttrMemoryReq)},
	{question.Words(`\bresource limits?\b`), "memory or CPU limit",
		either(unset(kube.AttrMemoryLimit), unset(kube.AttrCPULimit))},
	{question.Words(`\blimit`), "memory limit",
		unset(kube.AttrMemoryLimit)},
}

func unselected(
	kind inventory.Kind,
) func(inventory.Reader, []inventory.EntityID) bool {
	return func(m inventory.Reader, pods []inventory.EntityID) bool {
		return !slices.ContainsFunc(pods, func(p inventory.EntityID) bool {
			return len(selecting(m, p, kind)) > 0
		})
	}
}

func either(
	one, two func(inventory.Reader, []inventory.EntityID) bool,
) func(inventory.Reader, []inventory.EntityID) bool {
	return func(m inventory.Reader, pods []inventory.EntityID) bool {
		return one(m, pods) || two(m, pods)
	}
}

// unset reports a pod with a container that has no such figure.
func unset(
	attr string,
) func(inventory.Reader, []inventory.EntityID) bool {
	return func(m inventory.Reader, pods []inventory.EntityID) bool {
		for _, pod := range pods {
			for _, id := range containerIDs(m, pod) {
				if c, _ := m.Entity(id); number(c, attr) <= 0 {
					return true
				}
			}
		}
		return false
	}
}

// without lists the workloads that lack the guard the question names. A
// workload without a pod is not judged: its settings are not known.
func (q asked) without(m inventory.Reader) string {
	for _, g := range guards {
		if !g.words.MatchString(q.text) {
			continue
		}
		var names []string
		total := 0
		for _, kind := range []inventory.Kind{kube.KindDeployment,
			kube.KindStatefulSet, kube.KindDaemonSet} {
			for _, e := range q.within(m, kind) {
				pods := incident.PodsOf(m, e.ID, nil)
				if len(pods) == 0 {
					continue
				}
				total++
				if g.lacks(m, pods[:1]) {
					names = append(names, spaced(e.ID))
				}
			}
		}
		if len(names) == 0 {
			return "Every running workload in " + q.subject.label() +
				" has a " + g.name + "."
		}
		slices.Sort(names)
		return fmt.Sprintf("%d of %d running workloads in %s have no %s: ",
			len(names), total, q.subject.label(), g.name) +
			strings.ReplaceAll(listed(names), ";", ",") + "."
	}
	return ""
}
