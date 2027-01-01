package scenarios

import (
	"maps"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// oomLongRunScenarios are OOM kills that follow a long, healthy run.
func oomLongRunScenarios() []scenario {
	return []scenario{oomShortKillAfterLongRun()}
}

// oomShortKillAfterLongRun: service-a ran for eleven and a half hours at
// about half of its 512Mi limit and was OOM-killed. Its next run was
// killed after two minutes; the run after that is healthy. One quick
// kill after a long run below the limit says nothing about a need above
// the limit: no limit-too-low cause is stated.
func oomShortKillAfterLongRun() scenario {
	return scenario{
		expect: expectation{
			Name: "oom-short-kill-after-long-run",
			Description: "A container ran for hours at half its memory " +
				"limit and was OOM-killed; its next run was killed after " +
				"two minutes, and the run after that is healthy.",
			Root: "deployment/shop/service-a", Tier: "notify",
			MaxMessages: 3, MustNotBlame: []string{"node//n1"},
			Tail: duration(30 * time.Minute),
		},
		build: buildShortKillAfterLongRun,
	}
}

// runUse is what kwatch read of one ended run: its first and highest
// readings, in MiB, and its first and last reading times.
type runUse struct {
	start, peak  float64
	first, ended time.Time
}

// prev is the run as the previous run's history attributes.
func (r runUse) prev() map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrMemoryPrevStart: inventory.Number(r.start * mib),
		kube.AttrMemoryPrevPeak:  inventory.Number(r.peak * mib),
		kube.AttrMemoryPrevEnded: inventory.Time(r.ended),
		kube.AttrMemoryPrevSeconds: inventory.Number(
			r.ended.Sub(r.first).Seconds()),
	}
}

// earlier is the run as the earlier run's history attributes.
func (r runUse) earlier() map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrMemoryEarlierStart: inventory.Number(r.start * mib),
		kube.AttrMemoryEarlierPeak:  inventory.Number(r.peak * mib),
		kube.AttrMemoryEarlierEnded: inventory.Time(r.ended),
		kube.AttrMemoryEarlierSeconds: inventory.Number(
			r.ended.Sub(r.first).Seconds()),
	}
}

// usedUpTo is the memory history with the day's peak, in MiB, and the
// attributes of the ended runs.
func usedUpTo(
	peak float64, runs ...map[string]inventory.Value,
) map[string]inventory.Value {
	out := map[string]inventory.Value{
		kube.AttrMemoryPeak24h: inventory.Number(peak * mib)}
	for _, run := range runs {
		maps.Copy(out, run)
	}
	return out
}

func buildShortKillAfterLongRun(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "service-a",
		"registry.example.com/service-a:3.1", 1)
	withMemoryLimit(w, "512Mi")
	run0 := c.now.Add(-11*time.Hour - 30*time.Minute)
	pod := w.pod(0, "n1", ranSince(run0))
	c.list(w.objects())
	c.list(pod)
	c.emit(oomHistory(c, pod, usedUpTo(371)))
	c.after(30 * time.Minute)
	killed0 := c.now.Add(-10 * time.Second)
	c.update(w.pod(0, "n1", ranSince(run0),
		oomRestarted(1, run0, killed0)))
	run1 := c.now
	long := runUse{start: 245, peak: 371, first: run0.Add(time.Minute),
		ended: killed0.Add(-30 * time.Second)}
	c.after(time.Minute)
	c.emit(oomHistory(c, pod, usedUpTo(371, long.prev())))
	c.after(time.Minute)
	killed1 := c.now.Add(-10 * time.Second)
	c.update(w.pod(0, "n1", ranSince(run0), crashOutOfMemory(1),
		ranFor(killed1.Sub(run1))))
	c.emit(oomHistory(c, pod, usedUpTo(401, long.prev())))
	c.after(40 * time.Second)
	c.update(w.pod(0, "n1", ranSince(run0),
		oomRestarted(2, run1, killed1)))
	short := runUse{start: 300, peak: 401, first: run1.Add(time.Minute),
		ended: killed1.Add(-30 * time.Second)}
	c.after(time.Minute)
	c.emit(oomHistory(c, pod, usedUpTo(401, short.prev(),
		long.earlier())))
}
