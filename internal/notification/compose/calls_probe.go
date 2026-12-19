package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// Wording of the rows that read a probe of a dependency from kwatch's
// own pod. The words say it is kwatch that saw it: the app's pod may
// reach the dependency by another path, or hold another trust store.
func init() {
	causeWords[explain.RuleExternalEndpointSlow] = causeWording{
		words: "connects slowly from kwatch's pod (the app's own " +
			"path is not measured)"}
	causeWords[explain.RuleExternalEndpointTLS] = causeWording{
		words: "does not complete a TLS handshake with kwatch"}
	causeCategories[explain.RuleExternalEndpointSlow] = categoryExternal
	causeCategories[explain.RuleExternalEndpointTLS] = categoryExternal
}

// probeEndpointWords are the words of an endpoint blamed through what
// kwatch's probe saw of it, by the finer mode of its cause.
func probeEndpointWords(mode detection.Mode) (string, bool) {
	switch {
	case mode.Within(explain.ModeEndpointSlow):
		return causeWords[explain.RuleExternalEndpointSlow].words, true
	case mode.Within(explain.ModeEndpointTLS):
		_, state, _ := strings.Cut(string(mode), ".")
		if strings.EqualFold(state, "untrusted") {
			return "presents a certificate kwatch does not trust (the " +
				"app's trust store is not read)", true
		}
		return causeWords[explain.RuleExternalEndpointTLS].words, true
	}
	return "", false
}
