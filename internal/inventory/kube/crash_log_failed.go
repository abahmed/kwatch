package kube

import "github.com/abahmed/kwatch/internal/inventory"

// failedRun reports a container that stopped with a failure and was
// never restarted, such as the container of a Job's pod with
// restartPolicy Never. Its current run is the one that failed, and its
// pod may be deleted soon after with its Job (a sync hook, a TTL), so
// the round reads that run at once, as it reads a crashed container's
// previous run. Without a current-run reader it reads nothing.
func (r *CrashLogRound) failedRun(e inventory.Entity) (crashRun, bool) {
	if r.cfg.Current == nil {
		return crashRun{}, false
	}
	state, _ := e.Attribute(AttrState)
	if state.Value.AsText() != "terminated" {
		return crashRun{}, false
	}
	restarts, _ := e.Attribute(AttrRestarts)
	count, _ := restarts.Value.AsNumber()
	code, hasCode := e.Attribute(AttrExitCode)
	exit, _ := code.Value.AsNumber()
	if count > 0 || !hasCode || exit == 0 {
		return crashRun{}, false
	}
	finished, _ := e.Attribute(AttrFinished)
	return crashRun{finished: finished.Value.AsTime(), current: true}, true
}
