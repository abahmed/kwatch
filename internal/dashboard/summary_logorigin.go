package dashboard

import (
	"maps"
	"slices"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// otherWorkloads stands for the workloads a line may come from when
// several of them could have logged it.
const otherWorkloads = "other workloads"

// lineAttrs are the lines the inventory keeps of a container: its
// first error line, its termination message and the log line of its
// failing probe. Investigation quotes them as they are.
var lineAttrs = []string{kube.AttrLastErrorLine, kube.AttrLastMessage,
	kube.AttrProbeLogLine}

// logOrigin is whose logs the captured lines are, as far as the
// inventory tells. Captured lines carry no source of their own.
type logOrigin struct {
	// byLine maps the signature of a line a container of the incident
	// keeps to the workload of that container, "" for the root's own.
	byLine map[string]string
	// elsewhere is where every other line comes from when the root's
	// own containers never ran, so they logged nothing: the one other
	// workload whose containers did, or otherWorkloads.
	elsewhere string
}

// of is the workload a captured line comes from, "" for the root's
// own, and whether the inventory tells; nil tells nothing.
func (o *logOrigin) of(line string) (from string, placed bool) {
	if o == nil {
		return "", false
	}
	if from, ok := o.byLine[lineKey(line)]; ok {
		return from, true
	}
	return o.elsewhere, o.elsewhere != ""
}

// logOriginOf reads the containers of p's pods. It is nil for a root
// that runs no pods of its own: its lines have no other side.
func logOriginOf(
	model inventory.Reader, p incident.Incident,
) *logOrigin {
	own := ownPods(model, p.Root)
	if len(own) == 0 {
		return nil
	}
	o := &logOrigin{byLine: map[string]string{}}
	// ran holds the workloads whose containers started, "" for the
	// root's own.
	ran := map[string]bool{}
	pods := slices.Concat(slices.SortedFunc(maps.Keys(own),
		compareEntities), incident.PodsOf(model, p.Root, memberIDs(p)))
	for _, pod := range pods {
		from := ""
		if !own[pod] {
			from = workloadLabel(model, pod)
		}
		for _, id := range containerIDs(model, pod) {
			if e, ok := model.Entity(id); ok {
				o.keep(e, from)
				ran[from] = ran[from] || hasRun(e)
			}
		}
	}
	o.elsewhere = elsewhereOf(ran)
	return o
}

// keep files the lines container e keeps under from. The first
// workload to keep a line has it, unless the root's own keeps it too.
func (o *logOrigin) keep(e inventory.Entity, from string) {
	for _, attr := range lineAttrs {
		line := text(e, attr)
		if line == "" {
			continue
		}
		key := lineKey(line)
		if _, seen := o.byLine[key]; !seen || from == "" {
			o.byLine[key] = from
		}
	}
}

// lineKey is what a kept line and a captured one share: the
// signature of the line as the page shows it, redacted.
func lineKey(line string) string {
	return format.Signature(redact.Evidence(line))
}

// elsewhereOf names where the lines come from when the root's own
// containers never ran (ran[""] is false): the one other workload
// whose containers did, else otherWorkloads; "" while the root's own
// could have logged.
func elsewhereOf(ran map[string]bool) string {
	if ran[""] {
		return ""
	}
	var names []string
	for name, did := range ran {
		if did && name != "" {
			names = append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return otherWorkloads
}

// ownPods are the pods of the root itself: its own pod, or the pods
// a workload owns. Only an application root has them.
func ownPods(
	model inventory.Reader, root inventory.EntityID,
) map[inventory.EntityID]bool {
	out := map[inventory.EntityID]bool{}
	if !incident.IsApplicationKind(root.Kind) {
		return out
	}
	if pod, ok := rootcause.PodOf(model, root); ok {
		out[pod] = true
		return out
	}
	for _, pod := range kube.OwnedPods(model, root) {
		out[pod] = true
	}
	return out
}

// workloadLabel names the workload a pod belongs to: "deployment api".
func workloadLabel(model inventory.Reader, pod inventory.EntityID) string {
	top := inventory.TopOwner(model, pod)
	return string(top.Kind) + " " + top.Name
}

// hasRun reports a container that started at least once: it runs,
// ended, or restarted. One that waits for its image never ran.
func hasRun(e inventory.Entity) bool {
	switch text(e, kube.AttrState) {
	case "running", "terminated":
		return true
	}
	return number(e, kube.AttrRestarts) > 0 ||
		text(e, kube.AttrLastReason) != ""
}
