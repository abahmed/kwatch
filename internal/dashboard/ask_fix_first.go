package dashboard

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
)

// fixFirst picks the workload to repair first of those named, by the order
// in which kwatch lists open problems; it reports whether it answered.
func (q asked) fixFirst(list []askSubject, out *AskResponse) bool {
	if len(list) < 2 {
		return false
	}
	type candidate struct {
		q     asked
		issue incident.Incident
	}
	var broken []candidate
	var names []string
	for _, subject := range list {
		one := q
		one.subject = subject
		names = append(names, subject.label())
		if open := one.open(); len(open) > 0 {
			broken = append(broken, candidate{one, open[0]})
		}
	}
	out.Sure, out.Kind, out.facts = true, "fix", []string{"fix"}
	if len(broken) == 0 {
		out.Answer = "No problem is open for " + strings.Join(names, ", ") +
			"."
		return true
	}
	slices.SortStableFunc(broken, func(a, b candidate) int {
		return lookFirst(a.issue, b.issue)
	})
	first := broken[0]
	why := ", the most urgent of them. "
	if len(broken) == 1 {
		why = ", the only one with an open problem. "
	}
	about := first.q.fix(out)
	out.Answer = "Start with " + first.q.subject.label() + why + out.Answer
	first.q.link(out, about)
	return true
}
