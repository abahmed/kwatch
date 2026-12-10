package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// Wording and category of the rows that blame a Service whose own
// declaration cannot carry the call, or a policy that isolates it.
func init() {
	for rule, w := range map[string]causeWording{
		"service-protocol-mismatch": {
			words: "exposes the port over UDP, but its callers use TCP"},
		"service-name-is-address": {
			words: "is an external name set to an IP address, which does " +
				"not resolve"},
		explain.RuleServiceTargetPortUnlistened: {
			words: "sends the port to a target port its pods do not declare"},
		"service-family-mismatch": {
			words: "uses an IP family its pods have no address in"},
		explain.RuleFinalizerHoldsAddresses: {
			words: "holds Terminating pods that keep their addresses in use"},
		"policy-isolates-backend": {
			words: "cuts off every pod of the service the API server calls"},
	} {
		causeWords[rule] = w
		causeCategories[rule] = categoryDependency
		if rule == explain.RuleFinalizerHoldsAddresses {
			causeCategories[rule] = categoryFinalizer
		}
	}
}

// targetPortWords says which two ports a Service's call is lost between,
// from the finer mode explain gives ("TargetPortUnlistened.8080.80"):
// "sends the port to 8080, but its pods declare only 80".
func targetPortWords(cause *rootcause.CauseRecord) (string, bool) {
	if cause.Rule != explain.RuleServiceTargetPortUnlistened {
		return "", false
	}
	parts := strings.SplitN(string(cause.Mode), ".", 3)
	if len(parts) != 3 {
		return "", false
	}
	declared := strings.Split(parts[2], ",")
	word := "port"
	if len(declared) > 1 {
		word = "ports"
	}
	return "sends the port to " + parts[1] + ", but its pods declare only " +
		word + " " + joinAnd(declared, maxPortsShown), true
}

// maxPortsShown bounds the declared ports a sentence names.
const maxPortsShown = 4

// targetPortSentences name both ports when the lead does not: "Service
// web sends the port to 8080, but its pods declare only port 80." The
// lead of a Service change says who changed it and when, not the ports
// the call is lost between.
func targetPortSentences(f caseFacts) []sentence {
	if f.p.Cause == nil {
		return nil
	}
	words, ok := targetPortWords(f.p.Cause)
	if !ok || strings.Contains(leadText(f), words) {
		return nil
	}
	text := "Service " + f.p.Cause.Root.Name + " " + words
	if change := f.p.Cause.Change; change != nil && change.Actor != "" {
		text += " (changed" + authoredBy(person(change.Actor)) + ")"
	}
	return []sentence{proof(weightChange, endSentence(text))}
}
