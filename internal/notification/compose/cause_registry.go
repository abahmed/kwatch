package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// registryPredicates say what a registry does wrong, after its name:
// "registry r.example rejects the credentials". They are keyed by the
// pull error class, like pullWords, which word the same class as a
// clause of its own for the proof. An image-level class never blames
// the registry.
var registryPredicates = map[string]string{
	"rate-limit": "is rate limiting pulls",
	"auth":       "rejects the credentials",
	"server":     "answers with server errors",
	"tls":        "presents a certificate that is not trusted",
	"network":    "cannot be reached",
}

// registryWords is what a registry does wrong.
func registryWords(cause *rootcause.CauseRecord) (string, bool) {
	if cause.Root.Kind != kube.KindRegistry {
		return "", false
	}
	class := strings.ToLower(string(cause.Mode))
	if alias, ok := pullClassOfMode[class]; ok {
		class = alias
	}
	words, ok := registryPredicates[class]
	return words, ok
}
