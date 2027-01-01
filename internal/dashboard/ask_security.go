package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// exposedToHost says what kwatch does not look for, and names the privileged
// containers, the one risk it reads.
func (q asked) exposedToHost(m inventory.Reader) string {
	const limits = "kwatch does not look for attacks or vulnerable images, " +
		"and does not list which containers run as root. "
	var found []string
	for _, e := range q.within(m, kube.KindContainer) {
		on, ok := e.Attribute(kube.AttrPrivileged)
		if yes, isBool := on.Value.AsBool(); !ok || !isBool || !yes ||
			q.subject.name != "" && !q.owns(m, e.ID) {
			continue
		}
		name := e.ID.Namespace + "/" + e.ID.Name
		if !slices.Contains(found, name) {
			found = append(found, name)
		}
	}
	if len(found) == 0 {
		return limits + "No container of " + q.subject.label() +
			" runs privileged"
	}
	slices.Sort(found)
	text := strings.Join(found[:min(len(found), 5)], ", ")
	if more := len(found) - 5; more > 0 {
		text += fmt.Sprintf(" and %d more", more)
	}
	return limits + "Privileged: " + text
}
