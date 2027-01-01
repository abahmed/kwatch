package detectors

import (
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// psiClear is how long a reported stall's reading must stay clearly
// below psiThreshold before the stall is over. A busy node's reading
// dips for a few minutes between bursts, and ending the finding at each
// dip recovers and reopens the same issue all morning.
const psiClear = 10 * time.Minute

// stallResources are the resources tasks stall on, first one first.
var stallResources = []stallResource{
	{kube.AttrMemoryPSI, "memory"}, {kube.AttrCPUPSI, "CPU"},
	{kube.AttrIOPSI, "disk IO"},
}

type stallResource struct{ attr, name string }

// stallFindings reports the resource the node's tasks stall on, once
// the stall has lasted psiSustain. Every resource is judged on every
// pass, so each keeps its own onset: a stall kept through its clearing
// hold must not delay another resource's stall that began meanwhile. A
// resource over the threshold now comes before one in its hold, and
// otherwise the first one first.
func stallFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	var best detection.Finding
	found := false
	for _, p := range stallResources {
		f, ok := stallOn(ctx, e, p)
		if ok && (!found || !best.Clearing.IsZero() && f.Clearing.IsZero()) {
			best, found = f, true
		}
	}
	if !found {
		return nil
	}
	return []detection.Finding{best}
}

// stallOn is the stall on one resource. A reading a little below the
// threshold keeps a stall going, so a value near it does not restart the
// wait with every sample, and a reported stall ends only after psiClear
// below that.
func stallOn(
	ctx detection.Context, e inventory.Entity, p stallResource,
) (detection.Finding, bool) {
	stall, ok := number(e, p.attr)
	if !ok {
		return heldStall(ctx, e, p)
	}
	key, told := "stall:"+p.attr, "stalled:"+p.attr
	var low time.Time
	over := crossed(ctx, key, stall, psiThreshold)
	if !over {
		if low = stallClearing(ctx, p.attr, told); low.IsZero() {
			return detection.Finding{}, false
		}
	}
	if p.attr == kube.AttrCPUPSI && stallFromLimits(ctx, e) {
		// The containers held at their own limits are the stall.
		return detection.Finding{}, false
	}
	since := ctx.Onset(key, time.Time{})
	if !sustained(ctx, key, since, psiSustain) {
		return detection.Finding{}, false
	}
	ctx.Onset(told, time.Time{})
	f := stallFinding(p.name, stall, since)
	f.Clearing = low
	return f, true
}

// heldStall keeps a reported stall while its reading is gone only
// because the kubelet cannot be read (holdReading): the node did not
// calm meanwhile. A stall that was clearing goes on clearing. The share
// of the last minute is unknown, so the evidence says since when the
// reading is stale instead.
func heldStall(
	ctx detection.Context, e inventory.Entity, p stallResource,
) (detection.Finding, bool) {
	key, told := "stall:"+p.attr, "stalled:"+p.attr
	staleSince, ok := holdReading(ctx, e, told, "held:"+p.attr)
	if !ok {
		return detection.Finding{}, false
	}
	var low time.Time
	if ctx.Ongoing("calm:" + p.attr) {
		if low = stallClearing(ctx, p.attr, told); low.IsZero() {
			return detection.Finding{}, false
		}
	}
	since := ctx.Onset(key, time.Time{})
	ctx.Onset(told, time.Time{})
	f := stallFinding(p.name, 0, since)
	f.Summary = "Node was under " + p.name + " pressure and the " +
		"kubelet cannot be read, so it is assumed to be still under " +
		"pressure"
	f.Evidence = []detection.Evidence{
		{Label: detection.EvidenceStalledOn, Value: p.name},
		staleEvidence(staleSince),
	}
	f.Clearing = low
	return f, true
}

// stallClearing is when the reading of a reported stall went low, while
// it has been low for less than psiClear. Zero otherwise.
func stallClearing(ctx detection.Context, attr, told string) time.Time {
	if !ctx.Ongoing(told) {
		return time.Time{}
	}
	low := ctx.Onset("calm:"+attr, time.Time{})
	remaining := psiClear - ctx.Now.Sub(low)
	if remaining <= 0 {
		return time.Time{}
	}
	ctx.RecheckAfter(remaining)
	return low
}

// stallFinding is a node whose tasks stall on resource. The summary
// names the level and how long it held, as the reading the finding
// stands on; the exact share moves with every sample and stays in the
// evidence.
func stallFinding(
	resource string, stall float64, since time.Time,
) detection.Finding {
	return detection.Finding{
		Reason: reasons.NodePSIHigh, Severity: detection.Warning,
		Since: since,
		Summary: "Node is under " + resource + " pressure: tasks " +
			"waited for " + resource + " over " +
			strconv.Itoa(int(psiThreshold)) + "% of the time for " +
			strconv.Itoa(int(psiSustain.Minutes())) + " minutes",
		Evidence: []detection.Evidence{{
			Label: detection.EvidenceStalled,
			Value: strconv.Itoa(int(stall)) + "% of the last minute",
		}, {Label: detection.EvidenceStalledOn, Value: resource}},
	}
}
