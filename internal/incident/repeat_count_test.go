package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// A page and a notification count a return alike: every earlier
// occurrence people were told of, paged or not, is one more time.
func TestRepeatCountSameForPageAndNotify(t *testing.T) {
	paged := told(0, 20*time.Minute)
	paged.Page = true
	history := []Occurrence{told(-50*time.Minute, -30*time.Minute), paged}
	now := at(time.Hour)

	page := &Incident{Tier: Page, History: history}
	notify := &Incident{Tier: Notify, History: history}
	assert.Equal(t, 3, repeatTimes(page, now))
	assert.Equal(t, repeatTimes(page, now), repeatTimes(notify, now))
}

// One incident's count only grows: a return is at least one more than
// the count it told last, and the run it counts is not cut at
// RepageWindow of now when every gap in it is shorter.
func TestRepeatCountIsMonotonic(t *testing.T) {
	history := []Occurrence{
		told(0, 20*time.Minute),
		told(45*time.Minute, 65*time.Minute),
		told(90*time.Minute, 110*time.Minute),
		told(135*time.Minute, 155*time.Minute),
	}
	now := at(180 * time.Minute)
	p := &Incident{History: history, RepeatCount: 4}
	assert.Equal(t, 5, repeatTimes(p, now))
	assert.Equal(t, 3*time.Hour, RepeatWindow(*p, now))
	assert.Equal(t, "failing again: 5th time in 3h",
		repeatNote(repeatTimes(p, now), RepeatWindow(*p, now)))

	p.RepeatCount = 7
	assert.Equal(t, 8, repeatTimes(p, now), "never below the last count")
}

// A run starting within RepageWindow is told in RepageWindow; a gap
// longer than it ends the run.
func TestRepeatWindowKeepsTwoHoursForShortRuns(t *testing.T) {
	now := at(5 * time.Hour)
	p := &Incident{History: []Occurrence{
		told(0, 20*time.Minute),
		told(4*time.Hour, 4*time.Hour+20*time.Minute)}}
	assert.Equal(t, 2, repeatTimes(p, now))
	assert.Equal(t, RepageWindow, RepeatWindow(*p, now))
}

// Two reopens of one incident tell 2nd, then 3rd.
func TestReopenCountsGrow(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	failOnce(r, serviceA, 0, 20*time.Minute)
	for _, want := range []int{2, 3} {
		back := r.only().Resolved.Sub(at(0)) + 37*time.Minute
		failOnce(r, serviceA, back, back+20*time.Minute)
		assert.Equal(t, want, r.only().RepeatCount)
	}
	assert.Len(t, r.only().History, 2)
}
