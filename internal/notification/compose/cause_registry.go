package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// registryWords is what a registry does wrong.
func registryWords(cause *rootcause.CauseRecord) (string, bool) {
	if cause.Root.Kind != kube.KindRegistry {
		return "", false
	}
	class := strings.ToLower(string(cause.Mode))
	if alias, ok := pullClassOfMode[class]; ok {
		class = alias
	}
	words, ok := pullWords[class]
	return strings.TrimPrefix(words, "the registry "), ok
}
