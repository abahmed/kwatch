package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// runOf reports a Job that a CronJob started: the CronJob controller names
// its Jobs after it.
func runOf(cron, job inventory.EntityID) bool {
	return cron.Kind == kube.KindCronJob && job.Kind == kube.KindJob &&
		job.Namespace == cron.Namespace &&
		strings.HasPrefix(job.Name, cron.Name+"-")
}

// runPodOf reports a pod of a run a CronJob started: the run's Job is
// named after the CronJob and the schedule time ("sync-feed-29251930"),
// and its pods after the Job. Such a pod failing is the CronJob failing
// through its own work, not the failure spreading.
func runPodOf(cron, pod inventory.EntityID) bool {
	if cron.Kind != kube.KindCronJob || pod.Kind != kube.KindPod ||
		pod.Namespace != cron.Namespace {
		return false
	}
	rest, ok := strings.CutPrefix(pod.Name, cron.Name+"-")
	stamp, _, more := strings.Cut(rest, "-")
	return ok && more && stamp != "" &&
		strings.Trim(stamp, "0123456789") == ""
}

// lastRunSentence says that the run of a CronJob failed, and why in the
// words of the run's own finding. A run is the CronJob doing its work, so
// the failure is not "spreading" to it. named says an earlier sentence
// already led with the CronJob.
func lastRunSentence(
	home inventory.EntityID, homeName string, named bool, g spreadGroup,
) (string, bool) {
	if len(g.ids) != 1 || len(g.states) != 1 || !runOf(home, g.ids[0]) {
		return "", false
	}
	why, failing := strings.CutPrefix(g.states[0], "is failing: ")
	if !failing {
		return "", false
	}
	text := "Its last run, "
	if !named {
		text = "The last run of " + homeName + ", "
	}
	if !strings.HasPrefix(why, "failed ") {
		why = "failed: " + why
	}
	text += nameList(home, g.ids) + ", " + why
	return endSentence(text), true
}
