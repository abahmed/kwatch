package dashboard

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/redact"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// dependencyCause says the dependency a cause was read from: the one
// the workload's own log names, hedged as the title hedges it. It is an
// outside cause, so the page must not say none was found. "" for any
// other cause, and once the failures are explained elsewhere.
func dependencyCause(p incident.Incident) string {
	c := p.Cause
	if c.Rule != explain.DependencyLogRow || p.ExplainedElsewhere() != "" {
		return ""
	}
	name, quote := "a service it depends on", ""
	if dep, ok := explain.DependencyIn(c.SharedError); ok {
		dep.Host = redact.Credentials(dep.Host)
		line, _ := shortText(redact.Evidence(c.SharedError),
			maxProofDetail)
		name, quote = dep.Label(), " (from its log: “"+line+"”)"
	}
	words := "it cannot connect to " + name + quote
	switch rootcause.CertaintyOf(c) {
	case rootcause.LevelHigh:
		return sentence(upperFirst(words))
	case rootcause.LevelLikely:
		return sentence("Likely because " + words)
	}
	return upperFirst(words) + ", which might be related."
}
