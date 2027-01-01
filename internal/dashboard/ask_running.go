package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// maxRunningTold bounds the workloads one answer names.
const maxRunningTold = 6

// runningWords ask what the cluster or a namespace runs.
var runningWords = question.Words(
	`\blist(?: \w+){0,4} (?:deployments|workloads|services|apps)\b|` +
		`^(?:what is |what's )?installed\b|\binstalled (?:list|stuff)\b|` +
		`\bwhat(?:'s| is|s) (?:currently )?(?:running|deployed)` +
		`(?: (?:right )?now| here| in\b.*| on\b.*)?[?.! ]*$`)

// running counts the workloads of the cluster or namespace and names
// them, those without all replicas first.
func (q asked) running(m inventory.Reader) string {
	var short, whole []string
	for _, kind := range []inventory.Kind{kube.KindDeployment,
		kube.KindStatefulSet, kube.KindDaemonSet} {
		for _, id := range m.Entities(kind) {
			if q.subject.namespace != "" &&
				id.Namespace != q.subject.namespace {
				continue
			}
			e, _ := m.Entity(id)
			want, ready := wantedReplicas(e),
				number(e, kube.AttrReadyReplicas)
			name := id.Namespace + "/" + id.Name
			if ready < want {
				short = append(short, fmt.Sprintf("%s (%.0f of %.0f ready)",
					name, ready, want))
			} else {
				whole = append(whole, name)
			}
		}
	}
	total := len(short) + len(whole)
	if total == 0 {
		return "kwatch sees no workload in " + q.subject.label() + "."
	}
	slices.Sort(short)
	slices.Sort(whole)
	names := slices.Concat(short, whole)
	text := fmt.Sprintf("%d workloads in ", total)
	if total == 1 {
		text = "1 workload in "
	}
	text += q.subject.label()
	if len(short) == 0 {
		text += ", all replicas ready"
	} else {
		text += fmt.Sprintf(", %d without all replicas", len(short))
	}
	text += ": " + strings.Join(names[:min(total, maxRunningTold)], ", ")
	if more := total - maxRunningTold; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return sentence(text)
}
