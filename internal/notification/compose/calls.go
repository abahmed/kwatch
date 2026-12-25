package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// endpointClassWords say how calls to an external endpoint fail, by
// the class explain put after "EndpointFailing.".
var endpointClassWords = map[string]string{
	"refused":     "refuses connections",
	"unresolved":  "does not resolve",
	"tls":         "fails the TLS handshake",
	"unreachable": "cannot be reached",
	"erring":      "answers with errors",
}

// endpointWords follow an external endpoint's name: "external endpoint
// db.example.com:5432 refuses connections".
func endpointWords(mode detection.Mode) string {
	if words, ok := probeEndpointWords(mode); ok {
		return words
	}
	_, class, _ := strings.Cut(string(mode), ".")
	if words, ok := endpointClassWords[strings.ToLower(class)]; ok {
		return words
	}
	return causeWords[explain.RuleExternalEndpointFailing].words
}

// sameError ends the lead of a storm whose error is of no known kind.
const sameError = " with the same error"

// signatureLead names a storm with nothing to blame but its words:
// "api in shop and four other workloads keep crashing with the same
// error." The error itself is quoted by the next sentence.
func signatureLead(f caseFacts) string {
	subject := symptomSubject(f)
	others := otherWorkloads(f, subject)
	state := stateWords(f.p)
	if f.ok {
		state = beforeColon(leadState(f))
	}
	if others == 0 {
		return f.leadName(subject) + " " + state +
			" with an error other workloads share"
	}
	return kindOnlyLead(f, f.leadName(subject)+" and "+
		plural(others, "other workload")+" "+pluralPredicate(state)+
		sameError)
}

// otherWorkloads counts the workloads in the impact besides subject.
func otherWorkloads(f caseFacts, subject inventory.EntityID) int {
	n := 0
	for _, id := range f.p.Impact {
		if incident.IsWorkload(id.Kind) && id != subject {
			n++
		}
	}
	return n
}
