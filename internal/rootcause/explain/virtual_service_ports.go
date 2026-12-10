package explain

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ModeTargetPortUnlistened is a Service that sends the dialed port to a
// target port that none of the containers behind it declare. A finer
// mode names both sides: "TargetPortUnlistened.8080.80,443" is target
// port 8080 against declared ports 80 and 443.
const ModeTargetPortUnlistened detection.Mode = "TargetPortUnlistened"

// targetPortMode is the mode of the Service the call names when its
// target port is declared by no container behind it, or "" otherwise.
// A container that declares no port says nothing (declaring is
// optional), and so does a named target port.
func (v *view) targetPortMode(
	id inventory.EntityID, e inventory.Entity, call clusterCall,
) detection.Mode {
	target := targetOf(e, call.port)
	if target == "" {
		return ""
	}
	declared, ok := v.declaredBehind(id)
	if !ok || slices.Contains(declared, target) {
		return ""
	}
	return ModeTargetPortUnlistened + detection.Mode("."+target+"."+
		strings.Join(declared, ","))
}

// targetOf is the numeric target port the Service sends published to,
// read from its "port/PROTO->targetPort" list, or "".
func targetOf(e inventory.Entity, published int) string {
	if published == 0 {
		return ""
	}
	for _, entry := range strings.Split(attrText(e, kube.AttrPorts), ",") {
		port, rest, _ := strings.Cut(entry, "/")
		_, to, _ := strings.Cut(rest, "->")
		if _, err := strconv.Atoi(to); err == nil &&
			port == strconv.Itoa(published) {
			return to
		}
	}
	return ""
}

// declaredBehind are the sorted port numbers the containers of the pods
// the Service selects declare. It is not ok when no pod is selected or
// any pod has a container that declares no port.
func (v *view) declaredBehind(service inventory.EntityID) ([]string, bool) {
	seen := map[string]bool{}
	pods := sortedKeys(v.selected(service))
	for _, pod := range pods {
		ports := v.podPorts(pod)
		if len(ports) == 0 {
			return nil, false
		}
		for _, port := range ports {
			seen[port] = true
		}
	}
	if len(pods) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(seen))
	for port := range seen {
		out = append(out, port)
	}
	sort.Strings(out)
	return out, true
}

// podPorts are the port numbers the pod's containers declare.
func (v *view) podPorts(pod inventory.EntityID) []string {
	var out []string
	for _, id := range v.s.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		container, ok := v.s.Model.Entity(id)
		if !ok || id.Kind != kube.KindContainer {
			continue
		}
		for _, port := range strings.Split(
			attrText(container, kube.AttrContainerPorts), ",") {
			if port != "" {
				out = append(out, port)
			}
		}
	}
	return out
}
