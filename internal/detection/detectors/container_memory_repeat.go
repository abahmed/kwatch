package detectors

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// memoryKillKey is the state a container keeps from a memory kill on,
// for as long as its later runs are killed too.
const memoryKillKey = "memory-kill"

// killedReasons are the reasons a container whose run ended with a bare
// 137 is reported with: an init container is named by its role.
var killedReasons = []string{reasons.ExitKilled,
	reasons.CrashLoopBackOff, reasons.InitContainerError}

// withEarlierMemoryKill keeps a container that is killed again and again
// named by its memory kill. The runtime records "OOMKilled" only when it
// saw the kernel's notice in time: a container over its limit may read
// OOMKilled once and a bare exit code 137 on the next runs. The recorded
// kill stays the reason while every later run ended with 137 too and no
// failed liveness probe explains it.
func withEarlierMemoryKill(
	ctx detection.Context, e inventory.Entity, found []detection.Finding,
) []detection.Finding {
	if killedByMemory(e) {
		ctx.Onset(memoryKillKey, time.Time{})
		return found
	}
	if !killedAgain(ctx, e) {
		return found
	}
	if !ctx.Ongoing(memoryKillKey) {
		return withUnrecordedMemoryKill(ctx, e, found)
	}
	ctx.Onset(memoryKillKey, time.Time{})
	for i := range found {
		if !slices.Contains(killedReasons, found[i].Reason) {
			continue
		}
		found[i].Reason = reasons.OOMKilled
		found[i].Summary = containerRole(e) + " was killed for exceeding " +
			"its memory limit and keeps being killed"
		found[i].Evidence = append(append(found[i].Evidence,
			detection.Evidence{Label: "earlier termination",
				Value: reasons.OOMKilled}), memoryEvidence(e)...)
	}
	return found
}

// killedAgain reports whether the container's latest run, not long ago,
// ended with a bare SIGKILL that no liveness probe asked for.
func killedAgain(ctx detection.Context, e inventory.Entity) bool {
	exit, ok := number(e, kube.AttrLastExitCode)
	at := timestamp(e, kube.AttrLastFinished)
	if text(e, kube.AttrState) == "terminated" {
		exit, ok = number(e, kube.AttrExitCode)
		at = terminatedAt(e)
	}
	return ok && exit == exitSIGKILL && !at.IsZero() &&
		ctx.Now.Sub(at) <= restartRecency &&
		!livenessFailureAtExit(ctx, e, at)
}
