package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// probeKindWords says that the probe with the wrong port is the liveness
// probe: that one restarts the container, so what people see is a program
// that keeps exiting, and nothing else in the message says why.
func probeKindWords(cause *rootcause.CauseRecord, words string) string {
	if cause.Rule != explain.RuleProbePortMismatch || cause.Place == nil ||
		!strings.HasPrefix(cause.Place.Path, "livenessProbe.") {
		return words
	}
	return strings.Replace(words, "its probe", "its liveness probe", 1)
}
