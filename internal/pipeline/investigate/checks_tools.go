package investigate

import (
	"context"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxHealthyTools bounds the tool objects the report says are fine.
const maxHealthyTools = 6

// toolMakers are the tool objects (a cert-manager Certificate, an
// External Secrets ExternalSecret) that make an object the incident
// depends on, when a failure of that object could have caused it: the
// Secrets and ConfigMaps of pods that fail on their config or their
// image pull, and the TLS Secrets of an Ingress that is the root. A
// tool object fine beside a crash, an OOM kill or a failing probe rules
// nothing out, so it is not listed.
func toolMakers(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	subjects := toolSubjects(model, p)
	var made []inventory.EntityID
	for _, id := range firstUnique(subjects, len(subjects)) {
		made = append(made, id)
		for _, rel := range []inventory.RelationType{
			inventory.Mounts, inventory.References} {
			made = append(made, model.Related(id, rel,
				inventory.Outgoing)...)
		}
	}
	var out []inventory.EntityID
	for _, id := range firstUnique(made, len(made)) {
		out = append(out, model.Related(id, inventory.Produces,
			inventory.Incoming)...)
	}
	sortIDs(out)
	return firstUnique(out, len(out))
}

// toolSubjects are the objects whose made Secrets and ConfigMaps could
// explain p: its pods and workload for a config or image-pull failure,
// a config root itself, or an Ingress root.
func toolSubjects(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	switch {
	case hasMode(p, configModes), hasMode(p, registryModes):
		subjects := append([]inventory.EntityID{p.Root},
			incidentPods(model, p)...)
		if w, ok := workloadOf(model, p); ok {
			subjects = append(subjects, w)
		}
		return subjects
	case isConfigKind(p.Root.Kind), p.Root.Kind == kube.KindIngress:
		return []inventory.EntityID{p.Root}
	}
	return nil
}

// healthyTools are the linked tool objects that say Ready and carry no
// failing condition, at most maxHealthyTools.
func healthyTools(
	model inventory.Reader, p incident.Incident,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, id := range toolMakers(model, p) {
		e, ok := model.Entity(id)
		if !ok || !isReady(e) {
			continue
		}
		if _, custom := e.Attribute(kube.AttrCustom); !custom {
			continue
		}
		out = append(out, id)
	}
	return out[:min(len(out), maxHealthyTools)]
}

// isReady reports an object that says Ready=True and has no condition
// in a bad state.
func isReady(e inventory.Entity) bool {
	return conditionText(e, "Ready", "") == "True" &&
		len(failingConditions(e)) == 0
}

func hasHealthyTools(p incident.Incident, model inventory.Reader) bool {
	return len(healthyTools(model, p)) > 0
}

// readTools says which tool objects linked to the incident were read
// and are fine: "cert-manager Certificate api-tls" is Ready.
func readTools(
	_ context.Context, s Sources, p incident.Incident,
) []incident.Section {
	sec := newSection("")
	for _, id := range healthyTools(s.Model, p) {
		e, _ := s.Model.Entity(id)
		sec.fact(toolLabel(id, e), "Ready")
	}
	if len(sec.Facts) == 0 {
		return nil
	}
	return []incident.Section{sec.done()}
}

// toolLabel is "<tool> <Kind> <name>", the tool left out when its group
// is shared by several.
func toolLabel(id inventory.EntityID, e inventory.Entity) string {
	kind := textOf(e, kube.AttrKindName)
	if kind == "" {
		kind = string(id.Kind)
	}
	label := kind + " " + id.Name
	if tool := kube.ToolName(id.Group); tool != "" {
		label = tool + " " + label
	}
	return label
}
