package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// registersDriver reports whether the pod is given the driver's name:
// in its own driver names, or else in the arguments of the workload
// that owns it. A registrar carries the name inside a socket path, so a
// whole path segment counts.
func (v *view) registersDriver(
	pod inventory.EntityID, driver string,
) bool {
	if e, ok := v.s.Model.Entity(pod); ok &&
		namesDriverIn(attrText(e, kube.AttrDriverNames), driver) {
		return true
	}
	owner := rootcause.TopOwner(v.s.Model, pod)
	if owner == pod {
		return false
	}
	e, ok := v.s.Model.Entity(owner)
	return ok && namesDriverIn(attrText(e, kube.AttrTemplateQuoted), driver)
}

// namesDriverIn reports a space-separated list with an entry that is
// the driver's name or a path or a qualified name with it as a segment.
func namesDriverIn(list, driver string) bool {
	for _, entry := range strings.Fields(strings.ToLower(list)) {
		if entry == driver || segmentNames(entry, driver) {
			return true
		}
	}
	return false
}

// segmentNames reports a path whose segment is the driver's name, bare
// or as the registration socket "<driver>-reg.sock".
func segmentNames(entry, driver string) bool {
	for _, segment := range strings.Split(entry, "/") {
		if segment == driver ||
			segment == driver+kube.DriverSocketSuffix {
			return true
		}
	}
	return false
}

// errorNamesDriver reports an agent that registers the storage driver
// the effect's mount error names: the kubelet's own words name what the
// agent does, which is as specific as naming the agent itself. A
// DaemonSet registers what its pods or its template's arguments name.
func (v *view) errorNamesDriver(agent, effect inventory.EntityID) bool {
	driver := v.driverIn(effect)
	switch {
	case driver == "":
		return false
	case agent.Kind != kube.KindDaemonSet:
		return v.registersDriver(agent, driver)
	case v.anyRegisters(rootcause.OwnedPods(v.s.Model, agent), driver):
		return true
	}
	e, ok := v.s.Model.Entity(agent)
	return ok && namesDriverIn(attrText(e, kube.AttrTemplateQuoted), driver)
}
