package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// readAtStart tells whether an edit of the configuration of the workload
// needs a restart to take effect.
func (q asked) readAtStart(m inventory.Reader) string {
	pods := 0
	var refs []string
	for _, id := range q.subject.ids {
		for _, pod := range incident.PodsOf(m, id, nil) {
			e, ok := m.Entity(pod)
			if !ok {
				continue
			}
			pods++
			for _, ref := range strings.Split(
				text(e, kube.AttrFrozenConfig), ",") {
				ref = strings.ReplaceAll(ref, "/", " ")
				if ref != "" && !slices.Contains(refs, ref) {
					refs = append(refs, ref)
				}
			}
		}
	}
	switch {
	case pods == 0:
		return ""
	case len(refs) == 0:
		return q.subject.label() + " takes no variable or single file " +
			"from a ConfigMap or Secret. Files of a mounted one update " +
			"without a restart, but the app must read them again"
	}
	return q.subject.label() + " reads these only when it starts, so an " +
		"edit needs a restart: " + strings.ReplaceAll(listed(refs), ";", ",")
}

// openServices lists the Services reachable from outside the cluster.
func (q asked) openServices(m inventory.Reader) string {
	var rows []string
	for _, e := range q.within(m, kube.KindService) {
		kind := text(e, kube.AttrServiceType)
		if kind != "LoadBalancer" && kind != "NodePort" {
			continue
		}
		row := spaced(e.ID) + " (" + kind
		if kind == "LoadBalancer" && !flag(e, kube.AttrLoadBalancer) {
			row += ", no address yet"
		}
		rows = append(rows, row+")")
	}
	if len(rows) == 0 {
		return "No Service is of type LoadBalancer or NodePort"
	}
	slices.Sort(rows)
	return "Services open to the outside: " +
		strings.ReplaceAll(listed(rows), ";", ",")
}

// pastNodes counts the recorded problems of the nodes.
func (q asked) pastNodes() string {
	n := 0
	for _, p := range q.v.Incidents() {
		if p.Root.Kind == kube.KindNode {
			n++
		}
	}
	if n == 0 {
		// A shorter watch must not read as seven quiet days.
		if since := q.watched(q.now.Add(-incident.DefaultRemember)); since != "" {
			return "kwatch recorded no node problem." + since + " "
		}
		return "kwatch recorded no node problem in the last 7 days. "
	}
	return fmt.Sprintf("kwatch recorded %s in the last 7 days. ",
		counted(n, "node problem"))
}
