package detectors

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Probe failure thresholds. The kubelet records one Unhealthy event per
// failed probe, so probeFailureEvents matches the default failureThreshold.
const (
	unhealthyEvent     = "Unhealthy"
	probeFailureEvents = 3
	probeSustain       = 2 * time.Minute
	probeRecency       = 5 * time.Minute
	// probeNotReadyRecency is how old the newest Unhealthy event of a
	// container that is still not ready may be. The kubelet's event
	// spam filter lets one event per five minutes through after a
	// burst, so a steady failure shows events that are minutes apart.
	// The line quoted from the container's log lasts as long.
	probeNotReadyRecency = kube.ProbeNotReadyRecency
)

// probeKinds maps the kubelet's Unhealthy message prefix ("<Type> probe
// failed: ..." or "<Type> probe errored ...", pkg/kubelet/prober) to the
// finding it becomes.
var probeKinds = []struct {
	prefix  string
	reason  string
	summary string
	kind    string
}{
	{"Liveness probe", reasons.LivenessProbeFailed,
		"keeps failing its liveness probe", "liveness"},
	{"Readiness probe", reasons.ReadinessProbeFailed,
		"keeps failing its readiness probe", "readiness"},
	{"Startup probe", reasons.StartupProbeFailed,
		"keeps failing its startup probe", "startup"},
}

// probeFindings reports a running container whose probe keeps failing,
// before restarts accumulate into HighRestartCount. A failure counts when
// it repeated probeFailureEvents times or the container has been unready
// for probeSustain. Readiness and startup failures inside the container's
// startup budget, and probes failing while the pod shuts down, are
// expected. Each kind of probe is judged on its own newest event, so a
// liveness kill does not hide that readiness fails too: a container
// that is not ready is out of its Service whatever kills it.
func probeFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if ctx.Model == nil {
		return nil
	}
	notes := ctx.Model.Notes(e.ID, ctx.Now.Add(-probeNotReadyRecency))
	var out []detection.Finding
	for _, kind := range probeKinds {
		note, ok := latestProbeNote(notes, kind.prefix)
		if !ok {
			continue
		}
		keep, ok := probeVisible(ctx, e, note, kind.reason)
		if !ok {
			continue
		}
		ctx.RecheckAfter(note.At.Add(keep).Sub(ctx.Now) + time.Nanosecond)
		// The failure begins at the newest event when first reported
		// and keeps that start (keptSince): an event listed again
		// after a restart begins at its last sighting, so a failure
		// of hours would otherwise begin at the restart.
		out = append(out, keptSince(ctx, detection.Finding{
			Reason: kind.reason, Severity: detection.Warning,
			Since: note.At,
			Summary: probeSummary(ctx, e, note, kind.reason,
				kind.summary),
			Evidence: append(append(append(append(append(
				probeEvidence(note), probeLogEvidence(e, note)...),
				restartEvidence(e)...), throttleEvidence(e)...),
				probeCheckEvidence(e, kind.kind)...),
				killEvidence(ctx, e, note, kind.reason)...),
		}))
	}
	return out
}

// killEvidence is what a probe that kills (liveness, startup) knows of
// the run it ended: the first error line the crash-log round read from
// its previous log (a container killed by its probe leaves no
// termination message, and this line says why it never came up; quoted
// as is), and for liveness, the exit code of a run that ended on its
// own (detection.EvidenceExitedOnOwn).
func killEvidence(
	ctx detection.Context, e inventory.Entity, note inventory.Note,
	reason string,
) []detection.Evidence {
	if reason != reasons.LivenessProbeFailed &&
		reason != reasons.StartupProbeFailed {
		return nil
	}
	var out []detection.Evidence
	if line := text(e, kube.AttrLastErrorLine); line != "" {
		out = append(out, detection.Evidence{
			Label: detection.EvidenceError, Value: line})
	}
	if reason == reasons.LivenessProbeFailed && crashedByItself(ctx, e) {
		code, _ := number(e, kube.AttrLastExitCode)
		out = append(out, detection.Evidence{
			Label: detection.EvidenceExitedOnOwn,
			Value: strconv.Itoa(int(code))})
	}
	if reason == reasons.LivenessProbeFailed &&
		restartedForProbe(ctx, e, note) {
		restarts, _ := number(e, kube.AttrRestarts)
		out = append(out, detection.Evidence{
			Label: detection.EvidenceLivenessRestarted,
			Value: strconv.Itoa(int(restarts))})
	}
	return out
}

// restartEvidence is the container's restart count when it restarted:
// a probe failing between crashes is part of a restart loop.
func restartEvidence(e inventory.Entity) []detection.Evidence {
	restarts, ok := number(e, kube.AttrRestarts)
	if !ok || restarts < 1 {
		return nil
	}
	return []detection.Evidence{{Label: "restarts",
		Value: strconv.Itoa(int(restarts))}}
}

// latestProbeNote is the newest Unhealthy warning whose message starts
// with prefix.
func latestProbeNote(
	notes []inventory.Note, prefix string,
) (inventory.Note, bool) {
	var latest inventory.Note
	found := false
	for _, note := range notes {
		if note.Warning && note.Reason == unhealthyEvent &&
			strings.HasPrefix(note.Message, prefix) &&
			(!found || note.At.After(latest.At)) {
			latest, found = note, true
		}
	}
	return latest, found
}

// probeVisible decides whether a probe failure is reported now, and for
// how long the note keeps it alive. Only a readiness failure outlives
// probeRecency, and only while the container is still not ready.
func probeVisible(
	ctx detection.Context, e inventory.Entity, note inventory.Note,
	reason string,
) (time.Duration, bool) {
	liveness := reason == reasons.LivenessProbeFailed
	readiness := reason == reasons.ReadinessProbeFailed
	_, readyKnown := e.Attribute(kube.AttrReady)
	keep := probeRecency
	if readiness && readyKnown && !flag(e, kube.AttrReady) {
		keep = probeNotReadyRecency
	}
	// A container is ready only after its startup probe passed.
	if ctx.Now.Sub(note.At) > keep ||
		(!liveness && flag(e, kube.AttrReady)) ||
		(!liveness && (withinStartupBudget(ctx, e) ||
			podBooting(ctx, e) || podRollingOut(ctx, e))) ||
		!probeSustained(ctx, e, note) || shuttingDown(ctx, e) ||
		(liveness && (oneOffKill(e) || scatteredLiveness(e, note))) ||
		startingOnFreshNode(ctx, e) {
		return 0, false
	}
	return keep, true
}

func probeSustained(
	ctx detection.Context, e inventory.Entity, note inventory.Note,
) bool {
	if note.Count >= probeFailureEvents {
		return true
	}
	if _, known := e.Attribute(kube.AttrReady); !known ||
		flag(e, kube.AttrReady) {
		return false
	}
	return sustained(ctx, "probe-not-ready", valueSince(e, kube.AttrReady),
		probeSustain)
}

// withinStartupBudget reports a container still inside the time its own
// startup or readiness probe allows before failing: failures then are
// part of starting, not a problem.
func withinStartupBudget(ctx detection.Context, e inventory.Entity) bool {
	started := timestamp(e, kube.AttrStartedAt)
	seconds, ok := number(e, kube.AttrProbeBudget)
	if started.IsZero() || !ok {
		return false
	}
	budget := time.Duration(seconds) * time.Second
	return !sustained(ctx, "startup-budget", started, budget)
}

func shuttingDown(ctx detection.Context, e inventory.Entity) bool {
	pod, ok := owningPod(ctx, e)
	return ok && flag(pod, kube.AttrDeleting)
}

func probeEvidence(note inventory.Note) []detection.Evidence {
	evidence := append([]detection.Evidence{{Label: "probe",
		Value: note.Message}}, probeResultEvidence(note)...)
	if note.Count > 1 {
		evidence = append(evidence, detection.Evidence{
			Label: "failures", Value: strconv.Itoa(note.Count),
		})
	}
	return evidence
}

// podBooting reports a container whose pod starts in a booting node
// pool: its readiness and startup probes fail while the pool warms up.
func podBooting(ctx detection.Context, e inventory.Entity) bool {
	pod, ok := owningPod(ctx, e)
	return ok && bootGraceFor(ctx, pod) > 0
}

// podRollingOut reports a container whose pod is a young replica of a
// workload that is rolling out normally.
func podRollingOut(ctx detection.Context, e inventory.Entity) bool {
	pod, ok := owningPod(ctx, e)
	return ok && podStartingInRollout(ctx, pod)
}

// startingOnFreshNode reports a container of a young pod that has not
// restarted and runs on a node that just joined: the pod moved there
// when its node was lost, drained or reclaimed, and probes fail while it
// starts. That is the node's lifecycle, not a failure of the workload.
// It asks to look again when the pod or its node turns old: a probe
// that still fails then is reported, and so is any restart at once.
func startingOnFreshNode(ctx detection.Context, e inventory.Entity) bool {
	pod, ok := owningPod(ctx, e)
	if !ok || freshNodeGrace(ctx, pod) == 0 || restartedEver(ctx, pod) {
		return false
	}
	age := ctx.Now.Sub(timestamp(pod, kube.AttrCreated))
	ctx.RecheckAfter(youngPod - age + time.Nanosecond)
	return true
}

// restartedEver reports a pod with a container that restarted. A
// container that does not say how often it restarted counts as one that
// did not.
func restartedEver(ctx detection.Context, pod inventory.Entity) bool {
	for _, id := range ctx.Model.Related(pod.ID, inventory.PartOf,
		inventory.Incoming) {
		container, ok := ctx.Model.Entity(id)
		if !ok {
			continue
		}
		if restarts, known := number(container, kube.AttrRestarts); known &&
			restarts > 0 {
			return true
		}
	}
	return false
}
