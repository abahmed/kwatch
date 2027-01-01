package kube

import (
	"context"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/safego"
)

const (
	logSampleInterval = 30 * time.Second
	// minSampleReads and maxSampleReads bound the API calls of one
	// round: enough for every workload to have its turn within
	// sampleTurn rounds up to 320 workloads, never more than about one
	// call a second. A larger cluster has a longer turn: 1000 workloads
	// take 25 rounds, about 12 minutes (see minHistoryWindows).
	minSampleReads = 6
	maxSampleReads = 40
	// sampleTurn is how many rounds a turn of every workload should
	// take. A failure is told once several windows show it, so a long
	// turn is a late alert.
	sampleTurn = 8
	// sampleDeniedRounds is how many rounds a refused read holds every
	// sample back: a missing permission costs one request per 5 minutes.
	sampleDeniedRounds = 10
)

// SampleLogReader reads the recent output of a running container.
type SampleLogReader interface {
	SampleLines(
		ctx context.Context, container inventory.EntityID,
		since time.Duration,
	) ([]string, error)
}

// LogSampleConfig configures the log sample round.
type LogSampleConfig struct {
	Logs   SampleLogReader
	Model  inventory.Reader
	Now    func() time.Time
	Submit Submit
	// Paused, when set, reports that the API server is under pressure:
	// rounds read nothing while it holds. Sampling is optional work.
	Paused func() bool
	// Usual, when set, learns the error lines of ready pods.
	Usual *UsualLines
	// Store, when set, keeps the windows across restarts
	// (log_sample_save.go).
	Store SampleStore
}

// LogSampleRound samples the log of one Running and Ready pod of each
// workload every logSampleWindow and records how many error lines the
// window held, against the windows before it. It exists for the failure
// Kubernetes cannot see: pods that pass every platform check while the
// application reports errors. It reads a bounded number of logs a round
// (readsFor), one pod per workload, and a refused read stops it quietly.
type LogSampleRound struct {
	cfg LogSampleConfig
	// history holds, per workload, its recent windows, oldest first.
	history map[inventory.EntityID][]windowCount
	// rounds counts the passes made; deniedUntil is the round that may
	// read again after a refusal. start rotates the workloads.
	rounds, deniedUntil, start int
	// restored holds the windows restored at start until the model lists
	// their workload; saver is what was last saved (log_sample_save.go).
	restored map[inventory.EntityID][]windowCount
	saver    sampleSaver
}

// NewLogSampleRound builds the round.
func NewLogSampleRound(cfg LogSampleConfig) *LogSampleRound {
	return &LogSampleRound{cfg: cfg,
		history: map[inventory.EntityID][]windowCount{}}
}

// Run samples every logSampleInterval until ctx ends.
func (r *LogSampleRound) Run(ctx context.Context) {
	r.loadSaved()
	ticker := time.NewTicker(logSampleInterval)
	defer ticker.Stop()
	for {
		safego.Do("log-sample-round", func() { r.Round(ctx) })
		r.saveSamples(false)
		select {
		case <-ctx.Done():
			r.saveSamples(true)
			return
		case <-ticker.C:
		}
	}
}

// Round makes one pass over the workloads that are due.
func (r *LogSampleRound) Round(ctx context.Context) {
	r.rounds++
	workloads := r.workloads()
	r.adoptRestored(workloads)
	r.forgetGone(workloads)
	if r.rounds < r.deniedUntil || len(workloads) == 0 ||
		(r.cfg.Paused != nil && r.cfg.Paused()) {
		return
	}
	observations, reads, stop := r.followUp(ctx, workloads)
	next := r.start
	for i := 0; i < len(workloads) && !stop; i++ {
		idx := (r.start + i) % len(workloads)
		container, ok := r.due(workloads[idx])
		if !ok {
			continue
		}
		next = idx
		if reads == readsFor(len(workloads)) || ctx.Err() != nil {
			break
		}
		reads++
		var observation *inventory.Observation
		observation, stop = r.sample(ctx, workloads[idx], container)
		if observation != nil {
			observations = append(observations, *observation)
		}
		next = (idx + 1) % len(workloads)
	}
	r.start = next
	if len(observations) > 0 {
		r.cfg.Submit(ctx, observations...)
	}
}

// readsFor is how many logs a round reads in a cluster of n workloads.
func readsFor(n int) int {
	return min(max((n+sampleTurn-1)/sampleTurn, minSampleReads),
		maxSampleReads)
}

// followUp reads first the workloads whose last window showed a failing
// call or a burst. Why: with many workloads a turn comes round every few
// minutes, and whether the call still fails, or the errors keep up, must
// not wait for it. It takes half of the round's reads at most, so the
// other workloads keep their turn.
func (r *LogSampleRound) followUp(
	ctx context.Context, workloads []inventory.EntityID,
) (out []inventory.Observation, reads int, stop bool) {
	for _, w := range workloads {
		windows := r.history[w]
		if n := len(windows); n == 0 ||
			windows[n-1].callFailure == "" && !windows[n-1].burst {
			continue
		}
		container, ok := r.due(w)
		if !ok {
			continue
		}
		if reads == readsFor(len(workloads))/2 || stop || ctx.Err() != nil {
			return out, reads, stop
		}
		reads++
		var observation *inventory.Observation
		observation, stop = r.sample(ctx, w, container)
		if observation != nil {
			out = append(out, *observation)
		}
	}
	return out, reads, stop
}

// due returns the container to read for a workload that is due and has
// a pod Running and Ready.
func (r *LogSampleRound) due(
	w inventory.EntityID,
) (inventory.EntityID, bool) {
	windows := r.history[w]
	if len(windows) > 0 &&
		r.cfg.Now().Before(windows[len(windows)-1].at.Add(logSampleWindow)) {
		return inventory.EntityID{}, false
	}
	return r.sampleTarget(w)
}

// sample reads one container and describes the window. stop is set by
// a refusal, which holds every read back.
func (r *LogSampleRound) sample(
	ctx context.Context, w, container inventory.EntityID,
) (observation *inventory.Observation, stop bool) {
	lines, err := r.cfg.Logs.SampleLines(ctx, container, logSampleWindow)
	if err != nil {
		return nil, r.refused(err)
	}
	pod, _, _ := strings.Cut(container.Name, "/")
	o := r.record(w, pod, lines)
	o.Attributes[AttrLogPod] = inventory.Text(pod)
	return &o, false
}

// workloads lists the workloads sampled, sorted.
func (r *LogSampleRound) workloads() []inventory.EntityID {
	var out []inventory.EntityID
	for _, kind := range []inventory.Kind{
		KindDeployment, KindStatefulSet, KindDaemonSet} {
		out = append(out, r.cfg.Model.Entities(kind)...)
	}
	return out
}

// record adds a window read from pod to the workload's history and
// describes it.
func (r *LogSampleRound) record(
	w inventory.EntityID, pod string, lines []string,
) inventory.Observation {
	now := r.cfg.Now()
	last := countErrors(lines, now, w.Namespace)
	last.pod = pod
	if n := len(r.history[w]); n > 0 {
		last.turn = r.history[w][n-1].turn + 1
	}
	earlier := recentWindows(r.history[w], now)
	markCallRun(earlier, &last)
	o := sampleObservation(w, now, last, earlier)
	last.burst = judgeBurst(last, earlier)
	r.history[w] = append(earlier, last)
	if last.callFailure != "" {
		klog.V(2).InfoS("sampled log shows a failing call",
			"component", "inventory", "operation", "log-sample",
			"workload", w.String(), "windows", len(earlier)+1,
			"since", last.callSince, "fromStart", last.callFromStart)
	}
	r.cfg.Usual.learn(w, r.history[w])
	return o
}

// refused notes a failed read and reports a refusal, which holds every
// read back. It is a permission gap, not an incident.
func (r *LogSampleRound) refused(err error) bool {
	if !apierrors.IsForbidden(err) {
		return false
	}
	r.deniedUntil = r.rounds + sampleDeniedRounds
	klog.V(1).InfoS("log sampling paused: pods/log not permitted",
		"component", "inventory", "operation", "log-sample")
	return true
}

// forgetGone drops the history of workloads the model no longer has.
func (r *LogSampleRound) forgetGone(live []inventory.EntityID) {
	if len(r.history) == 0 {
		return
	}
	keep := make(map[inventory.EntityID]bool, len(live))
	for _, id := range live {
		keep[id] = true
	}
	for id := range r.history {
		if !keep[id] {
			delete(r.history, id)
		}
	}
	r.cfg.Usual.keep(keep)
}
