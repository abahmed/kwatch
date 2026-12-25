package kube

import "github.com/abahmed/kwatch/internal/inventory"

// failedRun reports a container that is stopped with a failure: one that
// is never restarted, such as a Job's with restartPolicy Never, or one
// that waits for its next restart. Its current run is the one that
// failed. The run before it is of no use: the kubelet keeps the log of
// one ended run, so it is gone as soon as the current run ends too.
// Without a current-run reader it reads nothing.
func (r *CrashLogRound) failedRun(e inventory.Entity) (crashRun, bool) {
	if r.cfg.Current == nil {
		return crashRun{}, false
	}
	state, _ := e.Attribute(AttrState)
	if state.Value.AsText() != "terminated" {
		return crashRun{}, false
	}
	code, hasCode := e.Attribute(AttrExitCode)
	exit, _ := code.Value.AsNumber()
	if !hasCode || exit == 0 {
		return crashRun{}, false
	}
	finished, _ := e.Attribute(AttrFinished)
	// The run began after the one before it ended.
	before, _ := e.Attribute(AttrLastFinished)
	end := finished.Value.AsTime()
	return crashRun{finished: end, current: true,
		short: endedEarly(before.Value.AsTime(), end)}, true
}

// stillEnded reports lines read of the ended run they were asked for. A
// container that restarted meanwhile answers with its next run, which has
// printed nothing yet or has replaced the ended one in the model: the
// next round then reads the ended run as the previous one.
func (r *CrashLogRound) stillEnded(
	id inventory.EntityID, run crashRun, lines []string,
) bool {
	if len(lines) == 0 {
		r.retryAt[id] = r.rounds + 1
		return false
	}
	now, crashed := r.crashedRun(id)
	return crashed && now == run
}
