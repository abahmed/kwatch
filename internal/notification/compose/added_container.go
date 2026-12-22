package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// addedContainer is the container a change added, when path is that
// container or a field of it.
func addedContainer(change inventory.Change, path string) (string, bool) {
	for _, field := range change.Fields {
		m := containerAdded.FindStringSubmatch(field.Path)
		if m != nil && field.Before == "" && (path == field.Path ||
			strings.HasPrefix(path, field.Path+".")) {
			return m[1], true
		}
	}
	return "", false
}

// withoutAddedFields drops the fields of a container the same edit
// added: "container log-shipper added" says it, and "image unset →
// shipper:3" beside it reads like a changed image.
func withoutAddedFields(
	fields []inventory.FieldChange,
) []inventory.FieldChange {
	whole := inventory.Change{Fields: fields}
	var out []inventory.FieldChange
	for _, field := range fields {
		_, added := addedContainer(whole, field.Path)
		if !added || containerAdded.MatchString(field.Path) {
			out = append(out, field)
		}
	}
	return out
}

// addedContainerText is "container log-shipper" when all a change did
// was add one container.
func addedContainerText(change inventory.Change) (string, bool) {
	fields := withoutAddedFields(change.Fields)
	if len(fields) != 1 {
		return "", false
	}
	name, ok := addedContainer(change, fields[0].Path)
	return "container " + name, ok
}

// addedContainerPlace is the setting that stops a container the blamed
// change added: its own finding knows it, the change does not.
func addedContainerPlace(f caseFacts) (detection.Place, bool) {
	change := blamedChange(f)
	if change == nil {
		return detection.Place{}, false
	}
	for _, m := range failing(f.members) {
		if m.Place == nil || m.Entity.Namespace != f.p.Root.Namespace {
			continue
		}
		if _, ok := addedContainer(*change,
			"containers["+m.Place.Container+"]"); ok {
			return f.withObject(*m.Place)
		}
	}
	return detection.Place{}, false
}
