package explain

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// OwnDNSWeight is the support a release that set its pods' own resolver
// settings gets when their lookups are what fails.
const OwnDNSWeight = 0.1

// scoreOwnDNS supports a release that gave its pods their own resolver
// settings (dnsConfig) when a name does not resolve in them. The
// Service their error names, when it exists, says the name is right.
func scoreOwnDNS(v *view, c *candidate) outcome {
	set := false
	for _, change := range v.changesOf(c.id) {
		for _, field := range change.Fields {
			set = set || field.Path == kube.TemplateDNSConfig &&
				field.After != ""
		}
	}
	if !set {
		return outcome{}
	}
	for _, effect := range c.others() {
		text := v.errorText(effect)
		if !hasSignal(SignalDNS, text) {
			continue
		}
		return outcome{weight: OwnDNSWeight,
			code:   rootcause.ProofOwnDNS,
			fields: v.serviceNamedIn(text, c.id),
			text: "the release set its pods' own resolver settings " +
				"and their lookups fail"}
	}
	return outcome{}
}

// serviceNamedIn is the name and namespace of the one Service of the
// workload's namespace whose name the text holds as a word.
func (v *view) serviceNamedIn(
	text string, workload inventory.EntityID,
) []string {
	words := hostWords(text)
	var found []string
	for _, name := range v.serviceNames(workload.Namespace) {
		if name != workload.Name && slices.Contains(words, name) {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		return nil
	}
	return []string{found[0], workload.Namespace}
}

// hostWords are the words of a text a Service name can be one of.
func hostWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return r != '-' && (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

func init() {
	scorers = append(scorers, scorer{"own-dns", scoreOwnDNS})
}
