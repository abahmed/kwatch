package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// joinedService is the Service a blamed new workload was caught behind,
// or "".
func joinedService(f caseFacts) string {
	if !causeRuleIs(f, explain.RuleCalledServiceJoined) {
		return ""
	}
	_, name, _ := strings.Cut(string(f.p.Cause.Mode), "/")
	return name
}

// joinedLead names who fails, not the workload blamed, which is well:
// "api in shop (prod-eu-1) can't reach service db: deployment db-admin
// (created 13:00 UTC) gets part of its calls".
func joinedLead(f caseFacts) (string, bool) {
	service := joinedService(f)
	if service == "" {
		return "", false
	}
	root := f.p.Cause.Root
	text := f.leadName(callerWorkload(f)) + " can't reach service " +
		service + ": " + string(root.Kind) + " " + root.Name
	if change := f.p.Cause.Change; change != nil {
		text += " (created " + clock(change.At) +
			authoredBy(person(change.Actor)) + ")"
	}
	return text + " gets part of its calls", true
}

// joinedSentences say how it came to that, and what ends it.
func joinedSentences(f caseFacts) []sentence {
	service := joinedService(f)
	if service == "" {
		return nil
	}
	return []sentence{proof(weightChange, "The pods of "+
		f.p.Cause.Root.Name+" match the selector of service "+service+
		": give them other labels, or narrow the selector.")}
}
