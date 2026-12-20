package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// returnInHold announces a crash loop, lets it resolve, brings it back
// (told) and lets it recover again, so it sits in the longer hold of a
// failure that came back soon. It returns when the second recovery
// began.
func returnInHold(t *testing.T, r *rig, crash detection.Finding) time.Time {
	t.Helper()
	announced(t, r, crash)
	r.clear(at(2*time.Minute), crash)
	r.tick(at(2 * time.Minute))
	wantAction(t, r.tick(at(2*time.Minute+DefaultHold)), Resolve,
		"healthy for 3m0s")
	again := at(20 * time.Minute)
	r.raise(again, crash)
	wantAction(t, r.tick(again.Add(DefaultReviseSettle)), Update,
		ReasonFailingAgain)
	end := again.Add(5 * time.Minute)
	r.clear(end, crash)
	r.tick(end)
	return end
}

// The same failure back inside the hold says nothing: the thread's last
// word is still that it fails. It is a time all the same: the count the
// next told return says includes it.
func TestSameFailureInsideTheHoldIsSilent(t *testing.T) {
	r := newRig(t, Config{})
	crash := podSig("service-a")
	end := returnInHold(t, r, crash)

	back := end.Add(40 * time.Minute)
	r.raise(back, crash)
	for now := back; now.Before(back.Add(5 * time.Minute)); now = now.Add(
		10 * time.Second) {
		wantNone(t, r.tick(now))
	}
	assert.Equal(t, 3, r.only().RepeatCount)
}

// A return inside the hold that fails another way than people were
// last told is news: it is told as "failing again", with the count.
func TestNewFailureInsideTheHoldIsTold(t *testing.T) {
	r := newRig(t, Config{})
	crash := podSig("service-a")
	end := returnInHold(t, r, crash)

	back := end.Add(40 * time.Minute)
	pull := sig(entity(kube.KindPod, "service-a"),
		reasons.ImagePullBackOff, detection.Warning)
	r.raise(back, pull)
	ds := r.tick(back)
	wantAction(t, ds, Update, ReasonFailingAgain)
	require.Equal(t, Notify, ds[0].Incident.Tier)
	assert.Equal(t, 3, ds[0].Incident.RepeatCount)
}

// Before any told return, a new failure inside the first hold is no
// "failing again": the incident never said it was healthy.
func TestNewFailureBeforeAnyReturnIsNoFailingAgain(t *testing.T) {
	r := newRig(t, Config{})
	crash := podSig("service-a")
	announced(t, r, crash)
	r.clear(at(2*time.Minute), crash)
	r.tick(at(2 * time.Minute))

	pull := sig(entity(kube.KindPod, "service-a"),
		reasons.ImagePullBackOff, detection.Warning)
	back := at(2*time.Minute + time.Minute)
	r.raise(back, pull)
	for _, d := range r.tick(back) {
		assert.NotEqual(t, ReasonFailingAgain, d.Reason)
	}
	assert.Zero(t, r.only().RepeatCount)
}
