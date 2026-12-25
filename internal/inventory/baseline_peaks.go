package inventory

import (
	"math"
	"time"
)

// PeakMetric is the highest value in an hour of a signal that is recorded
// only while it is high, so a quiet workload stores nothing.
func PeakMetric(signal string) Metric { return Metric("peak/" + signal) }

// AddPeak records that metric of workload was as high as value at at. The
// highest of each hour becomes one sample.
func (b *Baselines) AddPeak(
	workload EntityID, metric Metric, value float64, at time.Time,
) {
	if workload.IsZero() || math.IsNaN(value) || value <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	base := b.baselineLocked(workload.String())
	b.rollHourLocked(base, at)
	if base.HourPeaks == nil {
		base.HourPeaks = map[Metric]float64{}
	}
	base.HourPeaks[metric] = max(base.HourPeaks[metric], value)
	base.Updated = at
}

// HoursAbove is in how many finished hours of the last week metric of
// workload reached value.
func (b *Baselines) HoursAbove(
	workload EntityID, metric Metric, value float64,
) int {
	stat, ok := b.Stat(workload, metric)
	if !ok {
		return 0
	}
	hours := 0
	for _, v := range stat.Recent {
		if v >= value {
			hours++
		}
	}
	return hours
}
