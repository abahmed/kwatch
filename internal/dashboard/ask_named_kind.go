package dashboard

import (
	"slices"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// kindsNamed are the kinds of object a question can name without naming
// one object: "the helm release is stuck" is about that problem, not about
// the most urgent one of the cluster.
var kindsNamed = []struct {
	words *question.Pattern
	kinds []inventory.Kind
}{
	{question.Words(`\bhelm\b`), []inventory.Kind{kube.KindHelmRelease}},
	{question.Words(`\bnodes?\b`), []inventory.Kind{kube.KindNode}},
	{question.Words(`\b(?:volumes?|pvcs?)\b`),
		[]inventory.Kind{kube.KindPVC}},
	{question.Words(`\bcron ?jobs?\b`),
		[]inventory.Kind{kube.KindCronJob, kube.KindJob}},
	{question.Words(`\bingress(?:es)?\b`),
		[]inventory.Kind{kube.KindIngress}},
	{question.Words(`\bhpa\b|\bauto ?scal\w*\b`),
		[]inventory.Kind{kube.KindHPA}},
}

// ofNamedKind keeps the issues of the kind the question names, when the
// question names no object and such an issue exists; else all of them.
func (q asked) ofNamedKind(list []incident.Incident) []incident.Incident {
	if !q.subject.whole() {
		return list
	}
	for _, k := range kindsNamed {
		if !k.words.MatchString(q.text) {
			continue
		}
		var kept []incident.Incident
		for _, p := range list {
			if slices.Contains(k.kinds, p.Root.Kind) {
				kept = append(kept, p)
			}
		}
		if len(kept) > 0 {
			return kept
		}
	}
	return list
}
