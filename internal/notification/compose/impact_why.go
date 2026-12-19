package compose

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
)

// impactWhy words what an affected object's own finding says it does
// and why, when that is more exact than "can't serve traffic": an
// Ingress whose TLS Secret is missing still serves, with the wrong
// certificate.
type impactWhy struct {
	does string
	// why words the finding from its evidence; empty when the evidence
	// does not say.
	why func(detection.Finding) string
}

var impactWhys = map[string]impactWhy{
	reasons.IngressTLSSecretMissing: {
		does: "serves HTTPS with the controller's default certificate",
		why:  missingTLSSecret,
	},
}

// missingTLSSecret names the Secrets the Ingress's TLS section points
// at that do not exist: "its TLS Secret shop-tls does not exist".
func missingTLSSecret(s detection.Finding) string {
	var names []string
	for _, e := range s.Evidence {
		if e.Label == "tls secret" && e.Value != "" {
			names = append(names, e.Value)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return "its TLS Secret " + names[0] + " does not exist"
	}
	return "its TLS Secrets " + joinAnd(names, len(names)) +
		" do not exist"
}

// impactWhySentences say, for each affected object whose own finding
// has an exact wording, what it does and why, and return the objects
// left for the plain "can't serve traffic" sentence.
func impactWhySentences(
	f caseFacts, subject inventory.EntityID, traffic []inventory.EntityID,
) ([]sentence, []inventory.EntityID) {
	var out []sentence
	var rest []inventory.EntityID
	for _, id := range traffic {
		text, ok := impactWhyText(f, subject, id)
		if !ok {
			rest = append(rest, id)
			continue
		}
		out = append(out, sentence{part: partConsequence, weight: 1,
			text: text})
	}
	return out, rest
}

// impactWhyText is the sentence for one affected object, when one of
// the incident's members is its finding with an exact wording.
func impactWhyText(
	f caseFacts, subject, id inventory.EntityID,
) (string, bool) {
	for _, s := range f.members {
		w, ok := impactWhys[s.Reason]
		if s.Entity != id || !ok {
			continue
		}
		why := w.why(s)
		if why == "" {
			return "", false
		}
		return upperFirst(nameList(subject, []inventory.EntityID{id})) +
			" " + w.does + ": " + why + ".", true
	}
	return "", false
}
