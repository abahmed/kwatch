package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// scoreRenamedService supports a release that pointed an environment
// variable from a Service that exists at one that does not: whatever
// the program logs about it, that name cannot answer. Only a variable
// that named a Service before is read, so a value that merely looks
// like a name is not taken for one.
func scoreRenamedService(v *view, c *candidate) outcome {
	if len(c.others()) == 0 || !v.s.synced(kube.KindService) {
		return outcome{}
	}
	for _, change := range v.changesOf(c.id) {
		for _, field := range change.Fields {
			before, after, ok := v.renamedService(field, c.id)
			if ok {
				return renamedServiceOutcome(before, after)
			}
		}
	}
	return outcome{}
}

// renamedService are the Services an edited variable named before, which
// exists, and names now, which does not.
func (v *view) renamedService(
	field inventory.FieldChange, workload inventory.EntityID,
) (before, after inventory.EntityID, ok bool) {
	_, rest, ok := containerPath(field.Path)
	if !ok || !strings.HasPrefix(rest, "env.") {
		return before, after, false
	}
	before, ok = clusterServiceID(hostOf(field.Before), workload)
	if !ok || !v.s.Model.Exists(before) {
		return before, after, false
	}
	after, ok = clusterServiceID(hostOf(field.After), workload)
	return before, after, ok && v.namesMissingService(after, workload)
}

func renamedServiceOutcome(before, after inventory.EntityID) outcome {
	return outcome{weight: MissingCallWeight,
		code:   rootcause.ProofNamesMissingService,
		fields: []string{after.Name, after.Namespace, before.Name},
		text: "the release names Service " + after.Name +
			", which does not exist"}
}

// hostOf is the host of a setting's value: "redis" of "redis",
// "redis:6379" and "redis://redis:6379/0".
func hostOf(value string) string {
	if _, rest, ok := strings.Cut(value, "://"); ok {
		value = rest
	}
	value, _, _ = strings.Cut(value, "/")
	if i := strings.LastIndexByte(value, '@'); i >= 0 {
		value = value[i+1:]
	}
	host, _, _ := strings.Cut(value, ":")
	return host
}

func init() {
	scorers = append(scorers, scorer{"renamed-service",
		scoreRenamedService})
}
