package kube

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The crash-log round reads a failed run's log once, when it sees the
// failure, and keeps the lines here as evidence for the incident: the
// pod of a failed Job, or a crashed pod a rollout replaced, may be
// deleted before the incident is investigated, and its log goes with
// it. The lines are the round's own read (redacted by the log reader),
// so keeping them costs no API call.
const (
	// maxKeptLogs bounds the containers kept, the oldest read go first.
	maxKeptLogs = 256
	// keptLogTTL is how long kept lines stay evidence.
	keptLogTTL = 24 * time.Hour
	// keptLogLines bounds the lines kept per container: the start of
	// the trouble and the most recent lines (CapturedLines).
	keptLogLines = crashTailLines
)

// KeptLog is the output of one failed run, read when the failure was
// seen. Previous is set when it was the run before the current one.
type KeptLog struct {
	Container inventory.EntityID
	Previous  bool
	At        time.Time
	Lines     []string
}

// LogKeep holds the last lines of the failed runs the crash-log round
// read. It is safe for concurrent use; a nil LogKeep keeps nothing.
type LogKeep struct {
	mu   sync.Mutex
	logs map[inventory.EntityID]KeptLog
	// gen moves with every keep, so a saver knows what changed.
	gen uint64
}

// NewLogKeep returns an empty keep.
func NewLogKeep() *LogKeep {
	return &LogKeep{logs: map[inventory.EntityID]KeptLog{}}
}

// keep records the lines of one failed run of container, read at at.
// A run that printed nothing keeps nothing.
func (k *LogKeep) keep(
	container inventory.EntityID, previous bool, at time.Time,
	lines []string,
) {
	if k == nil || len(lines) == 0 {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.logs[container] = KeptLog{Container: container, Previous: previous,
		At: at, Lines: CapturedLines(slices.Clone(lines), keptLogLines)}
	k.gen++
	k.trimLocked(at)
}

// trimLocked drops the expired logs, then the oldest past the bound.
func (k *LogKeep) trimLocked(now time.Time) {
	for id, l := range k.logs {
		if now.Sub(l.At) > keptLogTTL {
			delete(k.logs, id)
		}
	}
	for len(k.logs) > maxKeptLogs {
		var oldest inventory.EntityID
		var at time.Time
		for id, l := range k.logs {
			if at.IsZero() || l.At.Before(at) {
				oldest, at = id, l.At
			}
		}
		delete(k.logs, oldest)
	}
}

// OfPod returns the kept logs of pod's containers not older than
// keptLogTTL at now, by container name. They outlive the pod.
func (k *LogKeep) OfPod(pod inventory.EntityID, now time.Time) []KeptLog {
	if k == nil {
		return nil
	}
	prefix := pod.Name + "/"
	k.mu.Lock()
	defer k.mu.Unlock()
	var out []KeptLog
	for id, l := range k.logs {
		if id.Namespace == pod.Namespace &&
			strings.HasPrefix(id.Name, prefix) &&
			now.Sub(l.At) <= keptLogTTL {
			l.Lines = slices.Clone(l.Lines)
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b KeptLog) int {
		return strings.Compare(a.Container.Name, b.Container.Name)
	})
	return out
}

// size is how many containers the keep holds.
func (k *LogKeep) size() int {
	if k == nil {
		return 0
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.logs)
}
