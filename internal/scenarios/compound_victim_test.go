package scenarios

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/inventory"
)

var killedProcess = regexp.MustCompile(`victim process: ([^,\s]+)`)

// sharedVictim is a process that the kernel killed for memory on nodes of
// two parts, empty when there is none. An event names the process alone,
// so in one cluster it is the same program running out both nodes.
func sharedVictim(parts []compoundPart) string {
	seen := map[string]string{}
	for _, part := range parts {
		for _, entry := range part.log.Entries {
			o := entry.Observation
			if o.Kind != inventory.Noted {
				continue
			}
			m := killedProcess.FindStringSubmatch(o.Note.Message)
			if m == nil {
				continue
			}
			if by, ok := seen[m[1]]; ok && by != part.suffix {
				return m[1]
			}
			seen[m[1]] = part.suffix
		}
	}
	return ""
}
