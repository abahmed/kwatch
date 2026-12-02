package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// startFlapping puts the only incident of r in the Flapping state, as
// three recoveries inside the flap window would.
func startFlapping(r *rig) {
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	for _, p := range r.m.incidents {
		p.State = Flapping
	}
}

func TestFlappingIncidentSaysSoWhenTheFailureGrows(t *testing.T) {
	r := newRig(t, Config{})
	deploy := entity(kube.KindDeployment, "service-a")
	first := podOf(r, deploy, "service-a-a")
	r.raise(at(0), first)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")
	startFlapping(r)

	one := []detection.Finding{podOf(r, deploy, "service-a-b")}
	r.raise(at(time.Minute), one...)
	wantNone(t, r.tick(at(time.Minute)))

	var more []detection.Finding
	for _, name := range []string{"service-a-c", "service-a-d", "service-a-e",
		"service-a-f"} {
		more = append(more, podOf(r, deploy, name))
	}
	r.raise(at(2*time.Minute), more...)
	ds := r.tick(at(2 * time.Minute))
	wantAction(t, ds, Update, ReasonMaterialChange)
	assert.Equal(t, Flapping, ds[0].Incident.State)
	wantNone(t, r.tick(at(3*time.Minute)))
}

func TestFlappingPageKeepsItsReminder(t *testing.T) {
	r, start := pagedRig(t)
	startFlapping(r)

	wantNone(t, r.tick(start.Add(PageRemindAfter-time.Second)))
	wantAction(t, r.tick(start.Add(PageRemindAfter)), Update, ReasonReminder)
}

// An incident lowered to the digest without a message (here an idle
// webhook, see reassess) that then flaps has not grown: the lowering
// needs it Open, and every way into Flapping decides a message first,
// which records the size at the lowered tier. No swing reads as a
// "material change".
func TestFlapperLoweredQuietlyHasNotGrown(t *testing.T) {
	r := newRig(t, Config{})
	announced(t, r, deadBackend(detection.Warning))
	start := r.only().Announced
	wantNone(t, r.tick(start.Add(time.Hour)))
	require.Equal(t, Digest, r.only().Tier, "lowered without a word")

	now, flapped := start.Add(time.Hour), false
	for range 6 {
		now = now.Add(time.Minute)
		r.clear(now, deadBackend(detection.Warning))
		ds := r.tick(now)
		now = now.Add(time.Minute)
		r.raise(now, deadBackend(detection.Warning))
		ds = append(ds, r.tick(now)...)
		ds = append(ds, r.tick(now.Add(30*time.Second))...)
		for _, d := range ds {
			assert.NotEqual(t, ReasonMaterialChange, d.Reason)
		}
		flapped = flapped || r.only().State == Flapping
	}
	assert.True(t, flapped, "it flapped")
}
