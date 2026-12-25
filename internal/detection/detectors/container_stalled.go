package detectors

import (
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// stalledThreshold is the share of the last five minutes in which
// nothing in a container could run, above which it is stalled. Healthy
// containers stay under a few percent. The kernel averages the five
// minutes, so one reading shows a stall that lasts.
const stalledThreshold = 50.0

// stalledFindings report a container that is up and may even be ready
// while its processes stand still waiting for memory or for the disk:
// its callers see a slow service, and nothing fails. The CPU is left to
// the throttled finding.
//
// A container short of memory waits on the disk too: the kernel drops
// pages it still needs and it reads them back, which counts as both. So
// one finding is reported, and it names memory when at least half of the
// waiting was for that.
func stalledFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	memory, _ := number(e, kube.AttrMemoryStalledPct)
	disk, _ := number(e, kube.AttrDiskStalledPct)
	if max(memory, disk) < stalledThreshold {
		return nil
	}
	if memory >= disk/2 {
		return []detection.Finding{{
			Reason:   reasons.ContainerMemoryStalled,
			Severity: detection.Warning,
			Since:    ctx.Onset("memory-stalled", ctx.Now),
			Summary: "Stood still " + percentText(memory) + " of the " +
				"last 5 minutes waiting for memory" + ofMemoryLimit(e),
		}}
	}
	// A Job may read and write all the time it runs.
	if ofJob(ctx, e) {
		return nil
	}
	return []detection.Finding{{
		Reason:   reasons.ContainerDiskStalled,
		Severity: detection.Warning,
		Since:    ctx.Onset("disk-stalled", ctx.Now),
		Summary: "Stood still " + percentText(disk) + " of the last " +
			"5 minutes waiting for the disk",
	}}
}

// ofMemoryLimit says how much of its limit the container uses: " (62Mi
// of its 64Mi limit)", or "" without a limit.
func ofMemoryLimit(e inventory.Entity) string {
	used, seen := number(e, kube.AttrMemoryWorking)
	limit, limited := number(e, kube.AttrMemoryLimit)
	if !seen || !limited || limit <= 0 {
		return ""
	}
	return " (" + bytesText(used) + " of its " + bytesText(limit) + " limit)"
}

// ofJob reports a container of a Job's pod.
func ofJob(ctx detection.Context, e inventory.Entity) bool {
	workload, ok := workloadOfContainer(ctx, e)
	return ok && (workload.Kind == kube.KindJob ||
		workload.Kind == kube.KindCronJob)
}
