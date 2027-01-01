package kube

import (
	"math"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// podUsageObservations records container CPU and memory use and pod ephemeral
// storage use from the summary.
func (p *StatsPoller) podUsageObservations(
	node string, s statsSummary, now time.Time,
) []inventory.Observation {
	var observations []inventory.Observation
	for _, pod := range s.Pods {
		ns, name := pod.PodRef.Namespace, pod.PodRef.Name
		if name == "" {
			continue
		}
		for _, c := range pod.Containers {
			o, ok := p.containerUsage(node, readOf{ns, name,
				pod.PodRef.UID}, c, now)
			if ok {
				observations = append(observations, o)
			}
		}
		if e := pod.EphemeralStorage; e != nil {
			observations = append(observations, inventory.Observation{
				Kind: inventory.Observed, Source: StatsSource, At: now,
				Entity: inventory.CoreID(KindPod, ns, name),
				Attributes: map[string]inventory.Value{
					AttrEphemeralUsed: inventory.Number(float64(e.UsedBytes)),
				},
			})
		}
	}
	return observations
}

// readOf names the pod a reading is of; uid is empty when the source
// does not say (the metrics API).
type readOf struct {
	namespace, name, uid string
}

// containerUsage records one container's CPU and memory, if reported,
// and notes the readings in the usage history.
func (p *StatsPoller) containerUsage(
	node string, pod readOf, c statsContainer, now time.Time,
) (inventory.Observation, bool) {
	attrs := map[string]inventory.Value{}
	id := ContainerID(pod.namespace, pod.name, c.Name)
	if c.CPU.UsageNanoCores != nil || c.Memory.WorkingSetBytes != nil {
		p.memory.notePod(id, pod.uid)
	}
	if cpu := c.CPU.UsageNanoCores; cpu != nil {
		milli := float64(*cpu) / 1e6
		attrs[AttrCPUUsageMilli] = inventory.Number(milli)
		p.memory.noteCPU(id, node, now, milli)
	}
	if memory := c.Memory.WorkingSetBytes; memory != nil {
		attrs[AttrMemoryWorking] = inventory.Number(
			float64(*memory))
		p.memory.note(id, node, c.startTime(), now, float64(*memory))
	}
	if rss := c.Memory.RSSBytes; rss != nil {
		attrs[AttrMemoryRSS] = inventory.Number(float64(*rss))
	}
	setStalled(attrs, AttrMemoryStalledPct, c.Memory.PSI)
	setStalled(attrs, AttrDiskStalledPct, c.IO.PSI)
	if len(attrs) == 0 {
		return inventory.Observation{}, false
	}
	return inventory.Observation{
		Kind: inventory.Observed, Source: StatsSource, At: now,
		Entity: id, Attributes: attrs,
	}, true
}

// The share of the last five minutes in which every process of a
// container stood waiting for memory or for the disk, in percent.
const (
	AttrMemoryStalledPct = "memory.stalled.pct"
	AttrDiskStalledPct   = "disk.stalled.pct"
)

// minStalledPct is the share below which a stall is not kept: healthy
// containers wait a few percent of the time, a little more or less on
// every poll.
const minStalledPct = 10

func setStalled(
	attrs map[string]inventory.Value, name string, psi *psiStats,
) {
	if psi != nil && psi.Full.Avg300 >= minStalledPct {
		attrs[name] = inventory.Number(math.Round(psi.Full.Avg300))
	}
}
