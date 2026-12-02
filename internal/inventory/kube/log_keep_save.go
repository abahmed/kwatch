package kube

import (
	"strings"
	"time"

	"k8s.io/klog/v2"
)

// The kept lines outlive a restart: a deleted pod's log cannot be read
// again, so the copy the crash-log round kept is the only one. The
// round restores the saved lines when it starts, saves them at most
// every keptSaveEvery when they changed, and once more when it stops.
const (
	keptSaveEvery = 5 * time.Minute
	// keptClockSkew is how far in the future a saved read time may be
	// and still be believed: the next kwatch may run on another node.
	keptClockSkew = time.Minute
	// keptLineBytes bounds a restored line: what truncate leaves. A
	// longer one is cut like a fresh read's.
	keptLineBytes = maxMessageLength + len("…")
)

// KeptLogStore keeps the kept lines across restarts. SaveKept replaces
// everything stored with logs.
type KeptLogStore interface {
	LoadKept() ([]KeptLog, error)
	SaveKept(logs []KeptLog) error
}

// keepSaver is what the round last saved. Only Run touches it.
type keepSaver struct {
	saving bool
	saved  time.Time
	gen    uint64
	count  int
}

// loadKept restores the saved lines. When they cannot be read, this
// session's are not saved either, so a read failure never replaces
// good saved lines with none.
func (r *CrashLogRound) loadKept() {
	if r.cfg.Keep == nil || r.cfg.KeepStore == nil {
		return
	}
	logs, err := r.cfg.KeepStore.LoadKept()
	if err != nil {
		klog.ErrorS(err, "kept crash-log lines not restored and not saved",
			"component", "crash-logs", "operation", "load-kept")
		return
	}
	// The keep's generation is still the saver's (zero) unless lines
	// were kept before the load: those are saved at the next turn.
	restored := r.cfg.Keep.restore(logs, r.cfg.Now())
	r.saver.saving, r.saver.count = true, restored
	klog.V(2).InfoS("kept crash-log lines restored",
		"component", "crash-logs", "containers", restored)
}

// saveKept saves the kept lines when they changed, at most every
// keptSaveEvery, and always when final. A failed save is logged and
// retried at the next turn. The store is fenced by the state file's
// epoch, so a replica that lost the state lock cannot overwrite.
func (r *CrashLogRound) saveKept(final bool) {
	s := &r.saver
	if !s.saving {
		return
	}
	now := r.cfg.Now()
	if !final && !s.saved.IsZero() && now.Sub(s.saved) < keptSaveEvery {
		return
	}
	logs, gen := r.cfg.Keep.snapshot(now)
	if gen == s.gen && len(logs) == s.count {
		return
	}
	if err := r.cfg.KeepStore.SaveKept(logs); err != nil {
		klog.ErrorS(err, "kept crash-log lines not saved",
			"component", "crash-logs", "operation", "save-kept")
		return
	}
	s.saved, s.gen, s.count = now, gen, len(logs)
}

// snapshot returns the logs not older than keptLogTTL at now, and the
// keep's generation.
func (k *LogKeep) snapshot(now time.Time) ([]KeptLog, uint64) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.trimLocked(now)
	out := make([]KeptLog, 0, len(k.logs))
	for _, l := range k.logs {
		out = append(out, l)
	}
	return out, k.gen
}

// restore adds saved logs, bounded as keep bounds them. A log this
// session kept already is newer and stays. It returns how many the
// keep holds.
func (k *LogKeep) restore(logs []KeptLog, now time.Time) int {
	if k == nil {
		return 0
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, l := range logs {
		l, ok := boundKept(l, now)
		if _, held := k.logs[l.Container]; ok && !held {
			k.logs[l.Container] = l
		}
	}
	k.trimLocked(now)
	return len(k.logs)
}

// boundKept checks one saved log: a container's, read within
// keptLogTTL, with lines bounded like a fresh read's.
func boundKept(l KeptLog, now time.Time) (KeptLog, bool) {
	if l.Container.Kind != KindContainer ||
		!strings.Contains(l.Container.Name, "/") ||
		l.At.IsZero() || l.At.After(now.Add(keptClockSkew)) ||
		now.Sub(l.At) > keptLogTTL {
		return KeptLog{}, false
	}
	lines := make([]string, 0, min(len(l.Lines), 4*keptLogLines))
	for _, line := range l.Lines {
		if len(line) > keptLineBytes {
			line = truncate(line)
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return KeptLog{}, false
	}
	l.Lines = CapturedLines(lines, keptLogLines)
	return l, true
}
