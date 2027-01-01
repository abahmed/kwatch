package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection/judge"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// quickAtEveryStart reports a container killed soon after its last start
// (shortLastRun) when nothing kwatch read says the kill was a one-off:
// the run just before it, if kwatch read one, was short too or sat at
// the limit. A long run below the limit just before shows the need was
// under the limit then, and one quick kill after it shows no need above
// it. With no reading of the run before, the kubelet's account stands.
func quickAtEveryStart(container inventory.Entity) bool {
	return shortLastRun(container) && !healthyRunBefore(container)
}

// healthyRunBefore reports that kwatch read the run that ended just
// before the container's last run started, and that it lasted longer
// than OOMSteadyRun without sitting at the limit (satAtLimit).
func healthyRunBefore(container inventory.Entity) bool {
	limit, ok := judge.MemoryLimit(container)
	started, known := attrTime(container, kube.AttrLastStarted)
	if !ok || limit <= 0 || !known {
		return false
	}
	run, found := runBefore(container, started)
	return found && run.lasted > OOMSteadyRun &&
		!satAtLimit(run.first, run.peak, limit)
}

// readRun is one ended run of the container's memory history.
type readRun struct {
	first, peak float64
	lasted      time.Duration
}

// runHistories are the memory history's ended runs, newest first, as
// the names of their first reading, highest reading, last reading time
// and length.
var runHistories = [][4]string{
	{kube.AttrMemoryPrevStart, kube.AttrMemoryPrevPeak,
		kube.AttrMemoryPrevEnded, kube.AttrMemoryPrevSeconds},
	{kube.AttrMemoryEarlierStart, kube.AttrMemoryEarlierPeak,
		kube.AttrMemoryEarlierEnded, kube.AttrMemoryEarlierSeconds},
}

// runBefore is the newest run of the memory history that ended before
// started, when it ended within OOMRunMatchGap of it: the previous run
// if the last run was never read, else the earlier one. A run that
// ended longer before leaves runs between unread, and says nothing.
func runBefore(
	container inventory.Entity, started time.Time,
) (readRun, bool) {
	for _, names := range runHistories {
		ended, ok := attrTime(container, names[2])
		if !ok || !ended.Before(started) {
			continue
		}
		if started.Sub(ended) > OOMRunMatchGap {
			return readRun{}, false
		}
		first, _ := attrNumber(container, names[0])
		peak, _ := attrNumber(container, names[1])
		seconds, _ := attrNumber(container, names[3])
		return readRun{first: first, peak: peak,
			lasted: time.Duration(seconds * float64(time.Second))}, true
	}
	return readRun{}, false
}
