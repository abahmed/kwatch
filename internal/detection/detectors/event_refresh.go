package detectors

import (
	"regexp"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// StaleVolumeHold is how long a volume event must keep repeating on a
// ready pod before it is reported. The kubelet re-syncs the Secret and
// ConfigMap volumes of a running pod about once a minute and retries a
// failed mount with a backoff that tops out near two minutes, so a
// failure that lasts as long as an event stays current (EventWindow, 15
// minutes) has been retried many times: it is not the one-off timeout of
// a busy node but a volume that cannot refresh (a deleted key, missing
// RBAC, a failed secret rotation), and the pod runs on stale data.
const StaleVolumeHold = EventWindow

// volumeRefreshReasons are the events of a volume that cannot be mounted
// or refreshed. On a pod that is ready they say nothing about its
// readiness, so they only matter when they last.
var volumeRefreshReasons = map[string]bool{
	"FailedMount":        true,
	"FailedAttachVolume": true,
}

// volumeName finds the volume an event names, as in: failed for volume
// "cfg" : ...
var volumeName = regexp.MustCompile(`volume "([^"]+)"`)

// staleVolume reports a volume event that has been repeating for at
// least StaleVolumeHold.
func staleVolume(note inventory.Note) bool {
	return volumeRefreshReasons[note.Reason] &&
		note.At.Sub(note.FirstSeen) >= StaleVolumeHold
}

// refreshFinding turns the finding of a volume event that kept repeating
// on a ready pod into a low-priority one: the pod is still serving, so it
// never notifies or pages, and the summary says what is known.
func refreshFinding(
	e inventory.Entity, found detection.Finding, note inventory.Note,
) detection.Finding {
	if _, ready := readySince(e); !ready || !staleVolume(note) {
		return found
	}
	name := "a volume"
	if m := volumeName.FindStringSubmatch(note.Message); m != nil {
		name = m[1]
	}
	found.Severity = detection.Info
	found.Summary = "Cannot refresh volume " + name + ": " + note.Message +
		"; the pod is still serving"
	return found
}
