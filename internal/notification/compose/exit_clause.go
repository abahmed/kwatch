package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
)

// knownExits are the exits whose code says how the program ended: a
// command its image does not have, or the signal that stopped it.
var knownExits = []detection.Mode{detection.ModeExitNotExecutable,
	detection.ModeExitCommandNotFound, detection.ModeExitKilled,
	detection.ModeExitSegfault, detection.ModeExitIllegal,
	detection.ModeExitAborted, detection.ModeExitBusError,
	detection.ModeExitFloatingPoint}

// leadExits reports a lead finding in one of modes.
func leadExits(f caseFacts, modes ...detection.Mode) bool {
	if !f.ok {
		return false
	}
	for _, m := range modes {
		if findingMode(f.lead).Within(m) {
			return true
		}
	}
	return false
}

// exitSentences say how the program ended when the lead does not: a
// workload that never worked is told as that, and the exit code is then
// the best thing known about why. "It cannot run its command: the
// command was not found (exit code 127)."
func exitSentences(f caseFacts) []sentence {
	if !leadExits(f, knownExits...) ||
		strings.Contains(leadText(f), "exit code") {
		return nil
	}
	return []sentence{{part: partCause, text: "It " +
		predicate(f.lead.Entity, f.lead.Summary) + "."}}
}

// cannotRunCommand reports a container whose image lacks the command it
// runs, or holds it in a form that cannot run: nothing else is left to
// find.
func cannotRunCommand(f caseFacts) bool {
	return leadExits(f, detection.ModeExitNotExecutable,
		detection.ModeExitCommandNotFound)
}
