package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// settingFields are the object-level fields of a change that are a
// setting someone can set back.
var settingFields = map[string]bool{
	"spec.replicas": true, "spec.minReplicas": true,
	"spec.maxReplicas": true, "spec.selector": true, "spec.ports": true,
	"spec.rules": true, "spec.schedule": true, "spec.externalName": true,
}

// containerFields are the fields of a container, below
// "containers[name].", that are a setting someone can set back.
var containerFields = []string{
	"image", "resources.", "readinessProbe", "livenessProbe",
	"startupProbe", "command", "args", "ports",
}

// placeOfChange names the field a blamed change set: "containers[app].
// resources.limits.memory" becomes container app, field
// resources.limits.memory, and the value it was set to. Data of a
// ConfigMap or Secret is no setting of this kind, and a Secret never
// gives a value. An environment variable is named without its value.
// A change that set several settings names none of them, since picking
// one would guess, unless it scaled the object to zero: the replicas
// are then the place.
func placeOfChange(
	root inventory.EntityID, change inventory.Change,
) *detection.Place {
	if root.Kind == kube.KindSecret || root.Kind == kube.KindConfigMap ||
		change.Created || change.Deleted {
		return nil
	}
	var places []*detection.Place
	for _, field := range change.Fields {
		if fieldOfAddedContainer(change, field) {
			// Setting it back would mean nothing: there was none. The
			// change's other settings are then a guess too.
			return nil
		}
		if place := placeOfField(root, field); place != nil {
			places = append(places, place)
		}
	}
	if len(places) == 1 {
		return places[0]
	}
	for _, place := range places {
		if place.Path == replicasField && place.Value == "0" {
			return place
		}
	}
	return nil
}

// fieldOfAddedContainer reports a field of a container the same change
// added.
func fieldOfAddedContainer(
	change inventory.Change, field inventory.FieldChange,
) bool {
	name, _, ok := containerPath(field.Path)
	if !ok {
		return false
	}
	for _, other := range change.Fields {
		if other.Path == "containers["+name+"]" && other.Before == "" {
			return true
		}
	}
	return false
}

// replicasField is the object field that holds a workload's replicas.
const replicasField = "spec.replicas"

func placeOfField(
	root inventory.EntityID, field inventory.FieldChange,
) *detection.Place {
	if settingFields[field.Path] {
		return objectPlace(root, field.Path, field.After)
	}
	name, rest, ok := containerPath(field.Path)
	if !ok {
		return nil
	}
	if key, isEnv := strings.CutPrefix(rest, "env."); isEnv {
		return &detection.Place{Object: root, Container: name,
			Path: "env[" + key + "]"}
	}
	for _, prefix := range containerFields {
		if strings.HasPrefix(rest, prefix) {
			if port, moved := movedProbePort(rest, field); moved {
				return &detection.Place{Object: root, Container: name,
					Path: rest + ".port", Value: port}
			}
			return &detection.Place{Object: root, Container: name,
				Path: rest, Value: field.After}
		}
	}
	return nil
}

// movedProbePort reports a probe whose change moved its port: the
// summaries "http /healthz :8080 every 10s" before and after name
// different ports. The port, not the timing, is then what to set back.
func movedProbePort(
	rest string, field inventory.FieldChange,
) (string, bool) {
	if !strings.HasSuffix(rest, "Probe") {
		return "", false
	}
	before, after := summaryPort(field.Before), summaryPort(field.After)
	return after, before != "" && after != "" && before != after
}

// summaryPort is the port of a probe summary: its ":8080" word.
func summaryPort(summary string) string {
	for _, word := range strings.Fields(summary) {
		if port, ok := strings.CutPrefix(word, ":"); ok && port != "" {
			return port
		}
	}
	return ""
}

// containerPath splits a change path "containers[app].image" into the
// container name and the field below it.
func containerPath(path string) (name, rest string, ok bool) {
	body, found := strings.CutPrefix(path, "containers[")
	if !found {
		return "", "", false
	}
	name, rest, found = strings.Cut(body, "].")
	return name, rest, found && name != "" && rest != ""
}
