package compose

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// maxRollupNames is how many problems the one-line form of a roll-up
// names; the rest are counted.
const maxRollupNames = 3

// rollupNames names what fails in each of the decisions, for a channel
// that shows one line only: ": api in shop, cart in shop and two others".
func rollupNames(decisions []incident.Decision, now time.Time) string {
	var names []string
	for _, d := range decisions {
		f := proFacts(d, now)
		name := f.objectName(leadSubject(f))
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if rest := len(names) - maxRollupNames; rest > 0 {
		names = append(names[:maxRollupNames],
			numberWord(rest)+" "+verb(rest, "other", "others"))
	}
	joined := strings.TrimRight(joinWords(names), ".")
	if len(names) == 1 {
		// Several problems of one object.
		return " with " + joined
	}
	return ": " + joined
}
