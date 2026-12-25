package kube

import (
	"math"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Attributes the release round writes on a workload: what its running
// and ready pods measured on the newest version and on the one before
// it. They are readings side by side; none says the release did it.
const (
	// AttrReleaseSince is when the newest version was first measured.
	AttrReleaseSince = "release.since"
	// The memory attributes are the mean working set of one pod.
	AttrReleaseMemoryBefore = "release.memory.before.bytes"
	AttrReleaseMemoryAfter  = "release.memory.after.bytes"
	// The throttled attributes are the mean share of CPU periods in
	// which a container of a pod was held back, in percent.
	AttrReleaseThrottledBefore = "release.throttled.before.pct"
	AttrReleaseThrottledAfter  = "release.throttled.after.pct"
	// The errors attributes are the error lines one pod logs a minute.
	AttrReleaseErrorsBefore = "release.errors.before.per.minute"
	AttrReleaseErrorsAfter  = "release.errors.after.per.minute"
)

const (
	// releaseSource carries the comparison.
	releaseSource = "release-measures"
	// releaseReadings bounds the readings kept of a version, one a
	// round; releaseMinReadings is the fewest that are compared.
	releaseReadings    = 60
	releaseMinReadings = 5
	// releaseCompareFor is how long after a release the comparison is
	// told: later, the version before it is no longer news.
	releaseCompareFor = 24 * time.Hour
	mebibyte          = 1 << 20
)

// releaseMeasure is one kind of number compared between two versions.
type releaseMeasure struct {
	before, after string
	// step is what the stored mean is rounded to, so a steady workload
	// does not write a new value every round.
	step float64
}

const (
	measureMemory = iota
	measureThrottled
	measureErrors
	measureKinds
)

var releaseMeasures = [measureKinds]releaseMeasure{
	measureMemory: {AttrReleaseMemoryBefore, AttrReleaseMemoryAfter,
		mebibyte},
	measureThrottled: {AttrReleaseThrottledBefore,
		AttrReleaseThrottledAfter, 1},
	measureErrors: {AttrReleaseErrorsBefore, AttrReleaseErrorsAfter, 0.1},
}

// readings are the last values of one measure, oldest first.
type readings []float64

func (r *readings) add(v float64) {
	*r = append(*r, v)
	if extra := len(*r) - releaseReadings; extra > 0 {
		*r = append(readings(nil), (*r)[extra:]...)
	}
}

// mean is the average, rounded to step; false with too few readings.
func (r readings) mean(step float64) (float64, bool) {
	if len(r) < releaseMinReadings {
		return 0, false
	}
	sum := 0.0
	for _, v := range r {
		sum += v
	}
	return math.Round(sum/float64(len(r))/step) * step, true
}

// versionReadings are the measures of one version of a workload.
type versionReadings struct {
	version  string
	since    time.Time
	measures [measureKinds]readings
}

// releaseHistory holds the version a workload runs and the one before.
type releaseHistory struct {
	before, after *versionReadings
	// errorsAt is the time of the last log sample counted.
	errorsAt time.Time
	// told are the attributes last submitted.
	told map[string]inventory.Value
}

// switchTo makes version the newest one measured.
func (h *releaseHistory) switchTo(version string, now time.Time) {
	if h.after != nil && h.after.version == version {
		return
	}
	h.before = h.after
	h.after = &versionReadings{version: version, since: now}
}

// of is the kept version with that name; nil for any other.
func (h *releaseHistory) of(version string) *versionReadings {
	for _, v := range []*versionReadings{h.after, h.before} {
		if v != nil && v.version == version {
			return v
		}
	}
	return nil
}

// attributes are the measures both versions have enough readings of;
// empty when there is nothing to compare.
func (h *releaseHistory) attributes(
	now time.Time,
) map[string]inventory.Value {
	attrs := map[string]inventory.Value{}
	if h.before == nil || now.Sub(h.after.since) > releaseCompareFor {
		return attrs
	}
	for i, m := range releaseMeasures {
		before, ok := h.before.measures[i].mean(m.step)
		after, enough := h.after.measures[i].mean(m.step)
		if ok && enough {
			attrs[m.before] = inventory.Number(before)
			attrs[m.after] = inventory.Number(after)
		}
	}
	if len(attrs) > 0 {
		attrs[AttrReleaseSince] = inventory.Time(h.after.since)
	}
	return attrs
}
