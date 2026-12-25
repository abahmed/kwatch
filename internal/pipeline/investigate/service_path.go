package investigate

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// servicePathCheck tests, part by part, the path to the Service a failing
// call names, and says which part does not answer.
func servicePathCheck() check {
	return check{name: incident.CheckServicePath, title: "Path to Service",
		budget: apiReadBudget, applies: servicePathApplies, adds: true,
		quiet: true, summary: readServicePath}
}

func servicePathApplies(p incident.Incident, model inventory.Reader) bool {
	_, _, ok := calledService(p, model)
	return ok
}

func readServicePath(
	ctx context.Context, s Sources, p incident.Incident,
) Result {
	service, port, ok := calledService(p, s.Model)
	if !ok || s.ServicePath == nil {
		return Result{}
	}
	found, ok := s.ServicePath(ctx, service, port)
	if !ok {
		return Result{}
	}
	text := servicePathWords(found)
	if text == "" {
		return Result{}
	}
	return Result{Evidence: []incident.Fact{{Kind: incident.FactCheck,
		Subject: service.Name, Text: text}}}
}

// calledAddress is a host and port as an error names them.
var calledAddress = regexp.MustCompile(
	`\b([a-z0-9][a-z0-9.-]*[a-z0-9]):(\d{2,5})\b`)

// calledService is the Service, and its port, that the error of a member
// names by name or by address.
func calledService(
	p incident.Incident, model inventory.Reader,
) (inventory.EntityID, int, bool) {
	for _, m := range sortedMembers(p) {
		text := m.Summary
		for _, e := range m.Evidence {
			if e.Label == detection.EvidenceError {
				text += " " + e.Value
			}
		}
		for _, hit := range calledAddress.FindAllStringSubmatch(
			strings.ToLower(text), -1) {
			port, _ := strconv.Atoi(hit[2])
			if id, ok := serviceAt(model, m.Entity.Namespace,
				hit[1]); ok {
				return id, port, true
			}
		}
	}
	return inventory.EntityID{}, 0, false
}

// serviceAt is the Service host stands for, as a pod of namespace says
// it: "db", "db.data", "db.data.svc.cluster.local" or its address.
func serviceAt(
	model inventory.Reader, namespace, host string,
) (inventory.EntityID, bool) {
	parts := strings.Split(host, ".")
	if len(parts) == 4 && ipv4Address.MatchString(host) {
		for _, id := range model.Entities(kube.KindService) {
			if attributeText(model, id, kube.AttrClusterIP) == host {
				return id, true
			}
		}
		return inventory.EntityID{}, false
	}
	if len(parts) > 2 && parts[2] != "svc" {
		return inventory.EntityID{}, false
	}
	if len(parts) > 1 {
		namespace = parts[1]
	}
	id := inventory.CoreID(kube.KindService, namespace, parts[0])
	return id, model.Exists(id)
}

// servicePathWords states what separates the parts that answer kwatch
// from those that do not. When nothing answers it says nothing: kwatch's
// own network may be at fault.
func servicePathWords(r kube.ServicePathResult) string {
	name := r.Service.Name + "." + r.Service.Namespace
	port := strconv.Itoa(r.Port)
	up, down := nodesBySide(r.Pods)
	refused := !slices.ContainsFunc(r.Pods, func(p kube.PathPod) bool {
		return !p.Refused
	})
	switch {
	case refused:
		return "kwatch checked: the Ready pods of " + name +
			" refuse connections themselves, so the fault is not " +
			"on the way to them."
	case len(up) == 0:
		return ""
	case r.NameMissing || r.NameUnanswered:
		what := " does not resolve"
		if r.NameUnanswered {
			what = " gets no answer from DNS"
		}
		return "kwatch checked: the name " + name + what +
			", while its pods accept a connection from kwatch."
	case len(down) > 0:
		return "kwatch checked: the pods of " + name + " on " +
			strings.Join(up, " and ") + " accept a connection from " +
			"kwatch, those on " + strings.Join(down, " and ") + " do not."
	case !r.Reached:
		return "kwatch checked: the pods of " + name +
			" accept a connection from kwatch, its Service address " +
			r.Address + ":" + port + " does not."
	}
	return "kwatch checked: " + name + " resolves, and its Service " +
		"address and pods accept a connection from kwatch."
}

// nodesBySide are the nodes whose pods all answered, and those whose pods
// did not, sorted. A node with both is on neither side.
func nodesBySide(pods []kube.PathPod) (up, down []string) {
	reached, missed := map[string]bool{}, map[string]bool{}
	for _, p := range pods {
		if p.Reached {
			reached[p.Node] = true
		} else {
			missed[p.Node] = true
		}
	}
	for node := range reached {
		if !missed[node] {
			up = append(up, node)
		}
	}
	for node := range missed {
		if !reached[node] {
			down = append(down, node)
		}
	}
	slices.Sort(up)
	slices.Sort(down)
	return up, down
}
