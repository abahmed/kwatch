package detectors

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Resource thresholds.
const (
	limitWarning       = 90.0
	limitCritical      = 95.0
	throttleWarning    = 50.0
	cpuSustained       = 10 * time.Minute
	memorySustained    = 2 * time.Minute
	errorRateSustained = 3 * time.Minute
	errorRateWarning   = 1.0
	errorRateCritical  = 10.0
)

// ContainerResources detects containers close to their memory or CPU
// limit, and containers the kernel throttles heavily.
type ContainerResources struct{}

// Name implements detection.Detector.
func (ContainerResources) Name() string { return "container-resources" }

// Kinds implements detection.Detector.
func (ContainerResources) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindContainer}
}

// Detect implements detection.Detector.
func (ContainerResources) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	var out []detection.Finding
	if attr, what := memoryReading(e); attr != "" {
		pct, _ := ratio(e, attr, kube.AttrMemoryLimit)
		if pct >= limitWarning {
			// Memory moves with every sample and hovers around the
			// line, so the finding waits for a level that lasts.
			since := ctx.Onset("memory-high", valueSince(e, attr))
			if sustained(ctx, "memory-high", since, memorySustained) {
				used, _ := number(e, attr)
				limit, _ := number(e, kube.AttrMemoryLimit)
				s := levelFinding(pct, reasons.ContainerMemoryHigh, since,
					"Container uses "+percentText(pct)+" of its memory "+
						"limit ("+bytesText(used)+" of "+bytesText(limit)+
						", "+what+")")
				// Close to the limit is only usual, not safe, below the
				// critical level: that stays an interruption.
				memoryJudgement(ctx, e, used).
					keepUsual(pct < limitCritical).apply(&s)
				// Nothing was killed yet: the OOM kill is the failure.
				s.Advisory = true
				out = append(out, s)
			}
		}
	}
	out = append(out, stalledFindings(ctx, e)...)
	return append(out, cpuFindings(ctx, e)...)
}

// cpuFindings reports a container using nearly all of its CPU limit,
// one the kernel throttles heavily, and one held at its limit while its
// node stalls on CPU.
func cpuFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	var out []detection.Finding
	if pct, ok := ratio(e, kube.AttrCPUUsageMilli, kube.AttrCPULimit); ok &&
		pct >= limitWarning {
		// Usage changes with every sample, so its own Since restarts
		// on each one; the wait runs from when usage first went high.
		since := ctx.Onset("cpu-high", valueSince(e, kube.AttrCPUUsageMilli))
		if sustained(ctx, "cpu-high", since, cpuSustained) {
			out = append(out, detection.Finding{
				Reason:   reasons.ContainerCPUHigh,
				Severity: detection.Warning, Since: since,
				// High use is not a failure; throttling is reported
				// on its own.
				Advisory: true,
				Summary:  "CPU use is " + percentText(pct) + " of the limit",
			})
		}
	}
	if s, ok := throttleFinding(ctx, e); ok {
		out = append(out, s)
	}
	if s, ok := cpuCappedFinding(ctx, e); ok {
		out = append(out, s)
	}
	return out
}

// Keys of the throttle finding: throttleKey is the onset of heavy
// throttling, throttleTold marks a throttle that was reported.
const (
	throttleKey  = "cpu-throttled"
	throttleTold = "throttled:told"
)

// throttleFinding reports a container the kernel has throttled heavily
// for cpuSustained. Throttling slows requests down; it never fails
// them, so even heavy throttling is only a warning. A reported throttle
// whose reading is gone only because the kubelet cannot be read is
// held (holdReading).
func throttleFinding(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	pct, ok := number(e, kube.AttrThrottledPct)
	if !ok {
		return heldThrottle(ctx, e)
	}
	if pct < throttleWarning {
		return detection.Finding{}, false
	}
	since := ctx.Onset(throttleKey, valueSince(e, kube.AttrThrottledPct))
	if !sustained(ctx, throttleKey, since, cpuSustained) {
		return detection.Finding{}, false
	}
	ctx.Onset(throttleTold, time.Time{})
	return detection.Finding{
		Reason: reasons.ContainerCPUThrottled, Severity: detection.Warning,
		Since: since,
		Summary: "CPU is throttled " + percentText(pct) + " of the time; " +
			"requests slow down",
	}, true
}

// heldThrottle keeps a reported throttle through a kubelet that cannot
// be read: the limit did not change meanwhile.
func heldThrottle(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	staleSince, ok := holdReading(ctx, e, throttleTold, "held:throttle")
	if !ok {
		return detection.Finding{}, false
	}
	ctx.Onset(throttleTold, time.Time{})
	return detection.Finding{
		Reason: reasons.ContainerCPUThrottled, Severity: detection.Warning,
		Since: ctx.Onset(throttleKey, time.Time{}),
		Summary: "CPU was throttled over " + percentText(throttleWarning) +
			" of the time and the kubelet cannot be read, so it is " +
			"assumed to be still throttled",
		Evidence: []detection.Evidence{staleEvidence(staleSince)},
	}, true
}

// memoryReading picks the memory figure to compare with the limit: the
// resident set (anonymous memory) when the kubelet reports it, because
// file cache is reclaimed before the kernel kills anything; otherwise the
// working set. It returns the attribute and how the text names it, or ""
// when the container has no figure or no limit.
func memoryReading(e inventory.Entity) (attr, what string) {
	attr, what = kube.AttrMemoryRSS, "Resident memory (RSS)"
	if _, ok := ratio(e, attr, kube.AttrMemoryLimit); ok {
		return attr, what
	}
	attr, what = kube.AttrMemoryWorking, "Working set memory"
	if _, ok := ratio(e, attr, kube.AttrMemoryLimit); ok {
		return attr, what
	}
	return "", ""
}

// PodStorage detects pods close to their ephemeral-storage limit, which
// gets them evicted.
type PodStorage struct{}

// Name implements detection.Detector.
func (PodStorage) Name() string { return "pod-storage" }

// Kinds implements detection.Detector.
func (PodStorage) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindPod}
}

// Detect implements detection.Detector.
func (PodStorage) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	used, ok := number(e, kube.AttrEphemeralUsed)
	if !ok {
		return nil
	}
	limit, complete := podEphemeralLimit(ctx, e.ID)
	if !complete || limit == 0 {
		return nil
	}
	pct := 100 * used / limit
	if pct < limitWarning {
		return nil
	}
	s := levelFinding(pct, reasons.ContainerEphemeralStorageHigh,
		valueSince(e, kube.AttrEphemeralUsed),
		"Pod uses "+percentText(pct)+" of its ephemeral-storage limit ("+
			bytesText(used)+" of "+bytesText(limit)+")")
	// The eviction is the failure; nothing has been evicted yet.
	s.Advisory = true
	return []detection.Finding{s}
}

// podEphemeralLimit sums the running containers' ephemeral limits. It is
// complete only when every one of them has a limit: pod-wide usage says
// nothing about a limit that some container does not share.
func podEphemeralLimit(
	ctx detection.Context, pod inventory.EntityID,
) (float64, bool) {
	limit, complete := 0.0, true
	for _, c := range runningContainers(ctx, pod) {
		value, ok := number(c, kube.AttrEphemeralLimit)
		complete = complete && ok && value > 0
		limit += value
	}
	return limit, complete
}

// runningContainers returns a pod's app and sidecar containers. Regular
// init containers are excluded: they have finished and hold nothing.
func runningContainers(
	ctx detection.Context, pod inventory.EntityID,
) []inventory.Entity {
	var out []inventory.Entity
	for _, id := range ctx.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if c, ok := ctx.Model.Entity(id); ok && !flag(c, kube.AttrInit) {
			out = append(out, c)
		}
	}
	return out
}

// NodeHealth detects node network and container-runtime error rates.
// Pod limits above the node's capacity are not reported here: they are
// normal for burstable pods (see NodeCommitment).
type NodeHealth struct{}

// Name implements detection.Detector.
func (NodeHealth) Name() string { return "node-health" }

// Kinds implements detection.Detector.
func (NodeHealth) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindNode}
}

// Detect implements detection.Detector.
func (NodeHealth) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	var out []detection.Finding
	for _, r := range []struct{ attr, reason, what string }{
		{kube.AttrNetErrorRate, reasons.NodeNetworkErrors,
			"network errors"},
		{kube.AttrRuntimeErrRate, reasons.NodeRuntimeErrors,
			"container runtime errors"},
	} {
		rate, ok := number(e, r.attr)
		if !ok || rate < errorRateWarning {
			continue
		}
		since := ctx.Onset("errors/"+r.attr, valueSince(e, r.attr))
		if !sustained(ctx, "errors/"+r.attr, since, errorRateSustained) {
			continue
		}
		severity := detection.Warning
		if rate >= errorRateCritical {
			severity = detection.Critical
		}
		out = append(out, detection.Finding{
			Reason: r.reason, Severity: severity,
			Since: since,
			Summary: fmt.Sprintf("Node reports %.1f %s per second", rate,
				r.what),
		})
	}
	return out
}

func ratio(e inventory.Entity, usedAttr, limitAttr string) (float64, bool) {
	used, ok1 := number(e, usedAttr)
	limit, ok2 := number(e, limitAttr)
	if !ok1 || !ok2 || limit <= 0 {
		return 0, false
	}
	return 100 * used / limit, true
}

func levelFinding(
	pct float64, reason string, since time.Time, summary string,
) detection.Finding {
	severity := detection.Warning
	if pct >= limitCritical {
		severity = detection.Critical
	}
	return detection.Finding{
		Reason: reason, Severity: severity, Since: since, Summary: summary,
	}
}

// bytesText writes a byte count in the unit Kubernetes users write
// limits in: "470Mi", "1.8Gi".
func bytesText(b float64) string {
	const mi, gi = 1 << 20, 1 << 30
	if b >= gi {
		return strconv.FormatFloat(math.Round(b/gi*10)/10, 'f', -1, 64) +
			"Gi"
	}
	return strconv.FormatFloat(math.Round(b/mi), 'f', -1, 64) + "Mi"
}

func percentText(pct float64) string {
	return strconv.Itoa(int(pct)) + "%"
}
