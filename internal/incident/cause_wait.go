package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// causeWait is how much longer an incident settles while its cause is
// still thin: long enough for the next restart and the evidence that
// comes with it.
const causeWait = 30 * time.Second

// waitForCause lengthens the settle of an incident that would speak
// with a cause about to be replaced. Seconds later the kernel's own word
// names the memory limit, or a caller's log names the dependency that
// went away, and a second message corrects the first. A page never waits.
func waitForCause(p *Incident, settle time.Duration) time.Duration {
	if p.Tier != Notify || !thinCause(p) {
		return settle
	}
	return settle + causeWait
}

// watchedBefore are the reasons a detector reports only after it watched a
// Ready workload for minutes: failing calls in several log windows, and an
// address in the settings that cannot work.
var watchedBefore = map[string]bool{
	reasons.LogCallsFailing: true, reasons.ServiceAddressWrong: true}

// onlyWatched reports an incident known only from such findings. The
// minutes a settle waits for have already passed while kwatch watched.
func onlyWatched(p *Incident) bool {
	if p.Tier != Notify {
		return false
	}
	watched := false
	for key, f := range p.Members {
		if f.Advisory {
			continue
		}
		if !watchedBefore[key.Reason] {
			return false
		}
		watched = true
	}
	return watched
}

// thinCause reports a container killed by a signal with nothing yet to
// say who killed it, or a cause that is only possible.
func thinCause(p *Incident) bool {
	if p.Cause == nil {
		return hasReason(p, reasons.ExitKilled)
	}
	return rootcause.LevelOf(p.Cause.Score) == rootcause.LevelPossible
}
