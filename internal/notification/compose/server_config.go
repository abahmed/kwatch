package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// serverConfigCause reports a config blamed on the server's side of a
// call: the workload that loaded it is healthy, its callers fail.
func serverConfigCause(cause *rootcause.CauseRecord) bool {
	return cause != nil &&
		cause.Rule == explain.RuleCalledServiceConfigRejects
}

// serverConfigSentences say who loaded the change and who did not: "The
// pods behind service db loaded it, and api does not read it."
func serverConfigSentences(f caseFacts) []sentence {
	if !serverConfigCause(f.p.Cause) {
		return append(lostLabelSentences(f), joinedSentences(f)...)
	}
	_, service, ok := strings.Cut(string(f.p.Cause.Mode), "/")
	if !ok {
		return nil
	}
	return []sentence{proof(weightChange, "The pods behind service "+
		service+" loaded it, and "+affectedWorkload(f).Name+
		" does not read it.")}
}

// lostLabelSentences say what a release dropped: "Its new pods lack the
// label the network policy of service db lets in."
func lostLabelSentences(f caseFacts) []sentence {
	if f.p.Cause == nil ||
		f.p.Cause.Rule != explain.RuleReleaseDropsAllowedLabel {
		return nil
	}
	_, call, ok := strings.Cut(string(f.p.Cause.Mode), ".")
	service, _, _ := strings.Cut(call, ":")
	if !ok || service == "" {
		return nil
	}
	return []sentence{proof(weightChange, "Its new pods lack the label "+
		"the network policy of service "+service+" lets in.")}
}
