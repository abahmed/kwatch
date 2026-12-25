package kube

import (
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Many programs log errors all day and work: a retry that succeeds, a
// deprecated option, a health check cut short. When such a program
// crashes, its first error line is one of those and says nothing. The log
// samples of the workload's ready pods hold them, so the line that counts
// is the first one its healthy pods do not write.

const (
	// usualWindows is in how many sample windows of ready pods a line
	// must have come up to be usual, and usualAge how long ago for the
	// first time: a line that began shortly before the crash may be why.
	usualWindows = 3
	usualAge     = 15 * time.Minute
)

// UsualLines knows the error lines each workload writes while its pods
// are ready. The log sampler fills it; it is safe for concurrent use.
type UsualLines struct {
	model inventory.Reader
	now   func() time.Time
	mu    sync.Mutex
	seen  map[inventory.EntityID]map[string]usualLine
}

// usualLine is how often one folded line came up, and since when.
type usualLine struct {
	windows int
	first   time.Time
}

// NewUsualLines builds an empty UsualLines.
func NewUsualLines(
	model inventory.Reader, now func() time.Time,
) *UsualLines {
	return &UsualLines{model: model, now: now,
		seen: map[inventory.EntityID]map[string]usualLine{}}
}

// learn replaces what is known of workload by its recent windows.
func (u *UsualLines) learn(
	workload inventory.EntityID, windows []windowCount,
) {
	if u == nil {
		return
	}
	lines := map[string]usualLine{}
	for _, w := range windows {
		for key := range w.lines {
			line := lines[key]
			if line.windows == 0 || w.at.Before(line.first) {
				line.first = w.at
			}
			line.windows++
			lines[key] = line
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(lines) == 0 {
		delete(u.seen, workload)
		return
	}
	u.seen[workload] = lines
}

// keep drops the workloads not in live.
func (u *UsualLines) keep(live map[inventory.EntityID]bool) {
	if u == nil {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	for id := range u.seen {
		if !live[id] {
			delete(u.seen, id)
		}
	}
}

// Usual reports an error line the workload of container also writes while
// its pods are ready.
func (u *UsualLines) Usual(container inventory.EntityID, line string) bool {
	if u == nil {
		return false
	}
	pod, _, _ := strings.Cut(container.Name, "/")
	workload := TopOwner(u.model,
		inventory.CoreID(KindPod, container.Namespace, pod))
	u.mu.Lock()
	defer u.mu.Unlock()
	known, ok := u.seen[workload][foldLine(line)]
	return ok && known.windows >= usualWindows &&
		u.now().Sub(known.first) >= usualAge
}

// Unusual returns lines without the error lines that are usual for the
// workload of container, or lines when no other error is left.
func (u *UsualLines) Unusual(
	container inventory.EntityID, lines []string,
) []string {
	if u == nil {
		return lines
	}
	kept := slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
		return IsErrorLine(line) && u.Usual(container, line)
	})
	if FirstErrorLine(kept) == "" {
		return lines
	}
	return kept
}
