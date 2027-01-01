package kube

import (
	"sort"
	"time"
	"unicode/utf8"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
)

// The sampled windows outlast a restart. Without them an error storm
// that goes on when kwatch starts becomes the workload's baseline, and a
// call that keeps failing reads as failing from the start: the incidents
// restored about them would end while they go on. Only the windows of a
// workload with a burst, a failing call or a name that did not resolve
// are saved; any other learns its baseline again, as on a first start.
// The round restores the saved windows when it starts, takes them up
// once the model lists their workload, saves at most every
// sampleSaveEvery, and once more when it stops.
const (
	sampleSaveEvery = 5 * time.Minute
	// maxSavedSamples bounds the workloads saved, the most recently read
	// first, and maxSavedBytes the lines and numbers they hold, about.
	// maxSavedWindows is what one workload holds: a window at most
	// every logSampleWindow (due) within the history, and its oldest
	// quiet windows (recentWindows).
	maxSavedSamples = 256
	maxSavedBytes   = 2 << 20
	maxSavedWindows = int(logSampleHistory/logSampleWindow) +
		minQuietWindows + 1
	// savedWindowBytes is about what the numbers of one window take.
	savedWindowBytes = 128
)

// SampleStore keeps the sampled windows across restarts. SaveSamples
// replaces everything stored.
type SampleStore interface {
	LoadSamples() ([]SavedSample, error)
	SaveSamples(samples []SavedSample) error
}

// SavedSample is the windows of one workload, oldest first, without the
// lines they held.
type SavedSample struct {
	Workload inventory.EntityID
	Windows  []SavedWindow
}

// SavedWindow is one window without its lines: what judging the next
// windows needs.
type SavedWindow struct {
	At     time.Time
	Errors int
	Burst  bool
	Pod    string
	Turn   int
	// Calls are the failing calls the window showed, with their runs;
	// Told is the one it told, Warned and Missing what it said of it.
	Calls   []SavedCall
	Told    string
	Warned  bool
	Missing string
	// Unresolved are the names the window failed to resolve, with a
	// line for each.
	Unresolved map[string]string
}

// SavedCall is one failing call of a window and its run.
type SavedCall struct {
	Line      string
	Since     time.Time
	Run       int
	FromStart bool
}

// sampleSaver is what the round last saved. Only Run touches it.
type sampleSaver struct {
	saving bool
	saved  time.Time
}

// loadSaved restores the saved windows. When they cannot be read, this
// session's are not saved either, so a read failure never replaces good
// saved windows with none.
func (r *LogSampleRound) loadSaved() {
	if r.cfg.Store == nil {
		return
	}
	samples, err := r.cfg.Store.LoadSamples()
	if err != nil {
		klog.ErrorS(err, "sampled log windows not restored and not saved",
			"component", "inventory", "operation", "log-sample")
		return
	}
	now := r.cfg.Now()
	r.restored = map[inventory.EntityID][]windowCount{}
	for _, s := range samples {
		if len(r.restored) == maxSavedSamples ||
			!sampledKind(s.Workload.Kind) {
			continue
		}
		if windows := restoredWindows(s.Windows, now); len(windows) > 0 {
			r.restored[s.Workload] = windows
		}
	}
	r.saver.saving = true
	klog.V(2).InfoS("sampled log windows restored", "component",
		"inventory", "operation", "log-sample", "workloads",
		len(r.restored))
}

func sampledKind(kind inventory.Kind) bool {
	return kind == KindDeployment || kind == KindStatefulSet ||
		kind == KindDaemonSet
}

// restoredWindows checks the saved windows of one workload: read before
// now, in order, and within the history a window keeps.
func restoredWindows(saved []SavedWindow, now time.Time) []windowCount {
	var out []windowCount
	for _, s := range saved {
		if s.At.IsZero() || s.At.After(now.Add(keptClockSkew)) ||
			len(out) > 0 && !s.At.After(out[len(out)-1].at) {
			continue
		}
		out = append(out, restoredWindow(s))
	}
	out = recentWindows(out, now)
	return out[max(0, len(out)-maxSavedWindows):]
}

// restoredWindow is a saved window. It lists no lines: how often a line
// came up in it is unknown (capped), not zero.
func restoredWindow(s SavedWindow) windowCount {
	w := windowCount{at: s.At, errors: max(s.Errors, 0), burst: s.Burst,
		pod: s.Pod, turn: max(s.Turn, 0), capped: true,
		callWarned: s.Warned, callMissing: s.Missing}
	for name, line := range s.Unresolved {
		if len(w.unresolved) == maxTrackedLines {
			break
		}
		if w.unresolved == nil {
			w.unresolved = map[string]string{}
		}
		w.unresolved[name] = restoredLine(line)
	}
	for _, c := range s.Calls[:min(len(s.Calls), maxWindowCalls)] {
		run := newCallRun(restoredLine(c.Line))
		if c.Run > 0 && !c.Since.IsZero() {
			run.since, run.run, run.fromStart = c.Since, c.Run, c.FromStart
		}
		w.runs = append(w.runs, run)
		if c.Line == s.Told || w.callFailure == "" {
			w.callFailure, w.callSince, w.callRun, w.callFromStart =
				run.line, run.since, run.run, run.fromStart
		}
	}
	return w
}

// restoredLine bounds a saved line as a window bounds its lines. A line
// this round saved is never longer, so it keeps the fold that tells its
// call apart.
func restoredLine(line string) string {
	if utf8.RuneCountInString(line) <= maxQuotedLine {
		return line
	}
	return clipEnds120(line)
}

// adoptRestored takes up the restored windows of the workloads the model
// lists. Restored windows of a workload it never lists are dropped once
// they are older than the history.
func (r *LogSampleRound) adoptRestored(live []inventory.EntityID) {
	if len(r.restored) == 0 {
		return
	}
	for _, w := range live {
		if windows, ok := r.restored[w]; ok {
			if len(r.history[w]) == 0 {
				r.history[w] = windows
			}
			delete(r.restored, w)
		}
	}
	now := r.cfg.Now()
	for w, windows := range r.restored {
		if now.Sub(windows[len(windows)-1].at) > logSampleHistory {
			delete(r.restored, w)
		}
	}
}

// saveSamples saves the windows at most every sampleSaveEvery, and
// always when final. A failed save is logged and retried at the next
// round.
func (r *LogSampleRound) saveSamples(final bool) {
	s := &r.saver
	if !s.saving {
		return
	}
	now := r.cfg.Now()
	if !final && !s.saved.IsZero() && now.Sub(s.saved) < sampleSaveEvery {
		return
	}
	if err := r.cfg.Store.SaveSamples(r.snapshot()); err != nil {
		klog.ErrorS(err, "sampled log windows not saved",
			"component", "inventory", "operation", "log-sample")
		return
	}
	s.saved = now
}

// snapshot is what saveSamples saves: the workloads worth it, the most
// recently read first, at most maxSavedSamples and maxSavedBytes.
func (r *LogSampleRound) snapshot() []SavedSample {
	var out []SavedSample
	add := func(w inventory.EntityID, windows []windowCount) {
		if worthSaving(windows) {
			out = append(out, savedSample(w, windows))
		}
	}
	for w, windows := range r.history {
		add(w, windows)
	}
	for w, windows := range r.restored {
		add(w, windows)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i].Windows, out[j].Windows
		if at, bt := a[len(a)-1].At, b[len(b)-1].At; !at.Equal(bt) {
			return at.After(bt)
		}
		return out[i].Workload.String() < out[j].Workload.String()
	})
	size := 0
	for i, sample := range out {
		if size += savedSize(sample); i == maxSavedSamples ||
			size > maxSavedBytes {
			return out[:i]
		}
	}
	return out
}

// savedSize is about how many bytes a saved sample takes.
func savedSize(s SavedSample) int {
	size := 0
	for _, w := range s.Windows {
		size += savedWindowBytes + len(w.Pod) + len(w.Told) + len(w.Missing)
		for _, c := range w.Calls {
			size += len(c.Line)
		}
		for name, line := range w.Unresolved {
			size += len(name) + len(line)
		}
	}
	return size
}

// worthSaving reports windows a restart would lose something of: a
// burst, a failing call or a name that did not resolve.
func worthSaving(windows []windowCount) bool {
	for _, w := range windows {
		if w.burst || w.callFailure != "" || len(w.unresolved) > 0 {
			return true
		}
	}
	return false
}

func savedSample(w inventory.EntityID, windows []windowCount) SavedSample {
	out := SavedSample{Workload: w,
		Windows: make([]SavedWindow, len(windows))}
	quoted := map[string]bool{}
	for i := len(windows) - 1; i >= 0; i-- {
		c := windows[i]
		saved := SavedWindow{At: c.at, Errors: c.errors, Burst: c.burst,
			Pod: c.pod, Turn: c.turn, Told: c.callFailure,
			Warned: c.callWarned, Missing: c.callMissing,
			Unresolved: savedUnresolved(c.unresolved, quoted)}
		for _, run := range c.runs {
			saved.Calls = append(saved.Calls, SavedCall{Line: run.line,
				Since: run.since, Run: run.run, FromStart: run.fromStart})
		}
		out.Windows[i] = saved
	}
	return out
}

// savedUnresolved keeps the names a window failed to resolve, with a
// line only for the newest window of each: the line a name is reported
// with is its newest (persistentUnresolved).
func savedUnresolved(
	names map[string]string, quoted map[string]bool,
) map[string]string {
	if len(names) == 0 {
		return nil
	}
	out := make(map[string]string, len(names))
	for name, line := range names {
		if quoted[name] {
			line = ""
		}
		out[name], quoted[name] = line, true
	}
	return out
}
