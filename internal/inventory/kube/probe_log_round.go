package kube

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	// AttrProbeLogLine is the last line that names a failure in the
	// current log of a container that runs and does not do its work: its
	// probe fails, or it is an init container that does not finish.
	AttrProbeLogLine = "probe.log.line"

	probeLogSource = "probe-log"
	// probeLogRecency is how recent the newest failed probe of a
	// container that may be ready must be for its log to be read.
	probeLogRecency = 5 * time.Minute
	// ProbeNotReadyRecency is how old the newest failed readiness or
	// startup probe of a container that is still not ready may be. The
	// kubelet's event spam filter lets one event per five minutes through
	// after a burst, so a steady failure shows events minutes apart. The
	// readiness finding and the line quoted from the log both last this
	// long, so a failure still told never loses its line.
	ProbeNotReadyRecency = 15 * time.Minute
	// probeRereadRounds is how many rounds (5 minutes) pass before the
	// log of a container whose probe still fails is read again.
	probeRereadRounds = 10
	// longInit is how long an init container runs before its log is
	// read. It is shorter than the wait that reports it as stuck, so the
	// line is there when the cause is judged.
	longInit        = 2 * time.Minute
	unhealthyReason = "Unhealthy"
)

// CurrentLogReader reads the output of a container's current run.
type CurrentLogReader interface {
	CurrentRunLines(
		ctx context.Context, container inventory.EntityID,
	) ([]string, error)
}

// probeRead is the round's memory of one container's probe log: the
// round it was last read in, and the round a failed read may retry.
type probeRead struct {
	readAt, retryAt int
}

// probeAnswer matches the status code of an HTTP probe that got an
// answer ("HTTP probe failed with statuscode: 500", pkg/probe/http).
var probeAnswer = regexp.MustCompile(`statuscode: (\d{3})`)

// ProbeAnsweredStatus is the HTTP status a probe's application answered
// with, or zero when it did not answer (refused, timed out).
func ProbeAnsweredStatus(message string) int {
	m := probeAnswer.FindStringSubmatch(message)
	if m == nil {
		return 0
	}
	code, _ := strconv.Atoi(m[1])
	return code
}

// probePass reads the current log of the running containers that do not
// do their work (runsUnwell): the program is up and its log usually says
// what it waits for. Each container is read at most once per
// probeRereadRounds while that lasts.
func (r *CrashLogRound) probePass(
	ctx context.Context, containers []inventory.EntityID, pass *readPass,
) []inventory.Observation {
	if r.cfg.Current == nil || r.paused() {
		// Reading a running container's log is optional work: it
		// waits while the API server is under pressure.
		return nil
	}
	now := r.cfg.Now()
	var observations []inventory.Observation
	for _, id := range containers {
		if !r.runsUnwell(id, now) {
			observations = append(observations, r.forgetProbe(id, now)...)
			continue
		}
		if !r.probeDue(id) {
			continue
		}
		if pass.spent(ctx) {
			break
		}
		pass.reads++
		lines, err := r.cfg.Current.CurrentRunLines(ctx, id)
		state := r.probes[id]
		if err != nil {
			if r.refused(err, containers, pass) {
				break
			}
			state.retryAt = r.rounds + errorBackoffRounds
			r.probes[id] = state
			continue
		}
		r.denied.Store(false)
		r.probes[id] = probeRead{readAt: r.rounds}
		observations = append(observations,
			ProbeLogObservation(id, now, lines))
	}
	return observations
}

// probeDue reports a container whose probe log was never read, or was
// read probeRereadRounds ago, and is not waiting after a failed read.
func (r *CrashLogRound) probeDue(id inventory.EntityID) bool {
	state, read := r.probes[id]
	if !read {
		return true
	}
	if state.retryAt > r.rounds {
		return false
	}
	return state.readAt == 0 || r.rounds-state.readAt >= probeRereadRounds
}

// forgetProbe removes the line of a container that does its work again.
func (r *CrashLogRound) forgetProbe(
	id inventory.EntityID, now time.Time,
) []inventory.Observation {
	state, had := r.probes[id]
	if !had {
		return nil
	}
	delete(r.probes, id)
	if state.readAt == 0 {
		return nil
	}
	return []inventory.Observation{ProbeLogObservation(id, now, nil)}
}

// runsUnwell reports a container that is up and does not do its work.
// Without a restart the crash pass never reads its log, and the log is
// where it says why (a database or cache it cannot reach). It is one of:
//   - an init container that keeps running (longInit);
//   - a container whose newest failed probe, within probeLogRecency, was
//     answered with an HTTP error status;
//   - a container that is not ready and whose readiness or startup probe
//     failed last, within ProbeNotReadyRecency, answered or not: a
//     program that waits before it listens is refused.
func (r *CrashLogRound) runsUnwell(
	id inventory.EntityID, now time.Time,
) bool {
	e, ok := r.cfg.Model.Entity(id)
	if !ok {
		return false
	}
	if state, _ := e.Attribute(AttrState); state.Value.AsText() !=
		"running" {
		return false
	}
	init, _ := e.Attribute(AttrInit)
	if isInit, _ := init.Value.AsBool(); isInit {
		started, _ := e.Attribute(AttrStartedAt)
		since := started.Value.AsTime()
		return !since.IsZero() && now.Sub(since) >= longInit
	}
	newest := r.newestUnhealthy(id, now.Add(-ProbeNotReadyRecency))
	if ProbeAnsweredStatus(newest.Message) >= 400 &&
		now.Sub(newest.At) <= probeLogRecency {
		return true
	}
	ready, known := e.Attribute(AttrReady)
	isReady, isBool := ready.Value.AsBool()
	return known && isBool && !isReady &&
		startsFailing.MatchString(newest.Message)
}

// newestUnhealthy is the container's newest failed probe since since,
// or the zero note.
func (r *CrashLogRound) newestUnhealthy(
	id inventory.EntityID, since time.Time,
) inventory.Note {
	var newest inventory.Note
	for _, note := range r.cfg.Model.Notes(id, since) {
		if note.Warning && note.Reason == unhealthyReason &&
			!note.At.Before(newest.At) {
			newest = note
		}
	}
	return newest
}

// startsFailing is the kubelet's message for a failed probe of a
// container that is not serving yet.
var startsFailing = regexp.MustCompile(`^(Readiness|Startup) probe failed`)

// ProbeLogObservation is what the round records for a running container
// that does not do its work: the last line of its current log that
// names a failure, when there is one.
func ProbeLogObservation(
	id inventory.EntityID, at time.Time, lines []string,
) inventory.Observation {
	attrs := map[string]inventory.Value{}
	if line := LastFailureLine(lines); line != "" {
		attrs[AttrProbeLogLine] = inventory.Text(line)
	}
	return inventory.Observation{
		Kind: inventory.Observed, Source: probeLogSource,
		At: at, Entity: id, Attributes: attrs,
	}
}

// unwellLine matches what an application writes when its own health
// check fails: "unhealthy", "not ready", or a 5xx status it answered.
var unwellLine = regexp.MustCompile(`(?i)\bunhealthy\b|\bnot ready\b|` +
	`\b(status|code|http)[ =:/]*5\d\d\b`)

// LastFailureLine is the last line that names a failure and is not a
// stack frame. A running application says what is wrong with it now
// in its latest lines, so the last such line is the one quoted. It is
// quoted, never interpreted.
func LastFailureLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		if isTroubleLine(line) || (unwellLine.MatchString(line) &&
			!stackFrame.MatchString(line)) {
			return strings.TrimSpace(line)
		}
	}
	return ""
}

// paused reports an API server under pressure (CrashLogConfig.Paused).
func (r *CrashLogRound) paused() bool {
	return r.cfg.Paused != nil && r.cfg.Paused()
}
