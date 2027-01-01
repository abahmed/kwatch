package dashboard

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// mostUnused names the workloads that request the most CPU they do not use.
func (q asked) mostUnused(m inventory.Reader) string {
	type row struct {
		name string
		idle float64
		text string
	}
	var rows []row
	for _, kind := range []inventory.Kind{kube.KindDeployment,
		kube.KindStatefulSet, kube.KindDaemonSet} {
		for _, e := range q.within(m, kind) {
			var used, wanted float64
			for _, pod := range incident.PodsOf(m, e.ID, nil) {
				for _, id := range containerIDs(m, pod) {
					c, _ := m.Entity(id)
					used += number(c, kube.AttrCPUUsageMilli)
					wanted += number(c, kube.AttrCPUReq)
				}
			}
			if wanted > used {
				name := e.ID.Namespace + "/" + e.ID.Name
				rows = append(rows, row{name, wanted - used, fmt.Sprintf(
					"%s uses %s of %s", name, cpuAmount(int64(used)),
					cpuAmount(int64(wanted)))})
			}
		}
	}
	if len(rows) == 0 {
		return ""
	}
	slices.SortFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(b.idle, a.idle), cmp.Compare(a.name, b.name))
	})
	var out []string
	for _, r := range rows[:min(len(rows), 3)] {
		out = append(out, r.text)
	}
	return "Most CPU requested and not used: " + strings.Join(out, ", ")
}

// room tells what pods can still request on each node, and whether a node
// is down or under pressure.
func (q asked) room(m inventory.Reader) string {
	var rows []string
	down := 0
	for _, n := range q.nodes(m) {
		if !n.ready {
			down++
			continue
		}
		cpu, memory := n.cpuRoom, n.memoryRoom
		for _, pod := range m.Related(inventory.EntityID{
			Kind: kube.KindNode, Name: n.name}, inventory.RunsOn,
			inventory.Incoming) {
			for _, id := range containerIDs(m, pod) {
				c, _ := m.Entity(id)
				cpu -= int64(number(c, kube.AttrCPUReq))
				memory -= int64(number(c, kube.AttrMemoryReq))
			}
		}
		row := fmt.Sprintf("%s has %s and %s", n.name,
			cpuAmount(max(cpu, 0)), memoryAmount(max(memory, 0)))
		if len(n.pressure) > 0 {
			row += " (pressure: " + strings.Join(n.pressure, ", ") + ")"
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return ""
	}
	slices.Sort(rows)
	said := "All nodes are ready. "
	if down > 0 {
		said = fmt.Sprintf("%d of the nodes are not ready. ", down)
	}
	use, _ := q.metrics()
	return said + "Free for new pods to request: " + listed(rows) + ". " + use
}

// latestImages answers about images with no workload named: those without a
// fixed version, for which two pods may run different code.
func (q asked) latestImages(m inventory.Reader) string {
	if q.subject.name != "" {
		return ""
	}
	var loose, all []string
	for _, e := range q.within(m, kube.KindContainer) {
		image := text(e, kube.AttrImage)
		if image == "" || slices.Contains(all, image) {
			continue
		}
		all = append(all, image)
		last := image[strings.LastIndex(image, "/")+1:]
		if !strings.Contains(image, "@") && (!strings.Contains(last, ":") ||
			strings.HasSuffix(last, ":latest")) {
			loose = append(loose, image)
		}
	}
	if len(all) == 0 {
		return ""
	}
	said := "none uses the tag latest"
	if len(loose) > 0 {
		slices.Sort(loose)
		said = "these use the tag latest: " + listed(loose)
	}
	return fmt.Sprintf("%s run in %s, %s", counted(len(all), "image"),
		q.space(), said)
}
