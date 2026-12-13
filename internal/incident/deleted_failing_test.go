package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// resolveOf clears s at from and ticks until its incident resolves,
// returning the resolve decision.
func resolveOf(r *rig, s detection.Finding, from time.Duration) Decision {
	r.t.Helper()
	r.clear(at(from), s)
	for now := from; now <= from+time.Hour; now += 10 * time.Second {
		for _, d := range r.tick(at(now)) {
			if d.Action == Resolve {
				return d
			}
		}
	}
	r.t.Fatalf("incident of %s never resolved", s.Entity)
	return Decision{}
}

// failing raises s, ticks it into an announcement and returns the rig.
func failing(t *testing.T, s detection.Finding) *rig {
	r := newRig(t, Config{})
	r.observe(s.Entity)
	r.raise(at(0), s)
	r.tick(at(0))
	r.tick(at(2 * time.Minute))
	return r
}

// A failing object deleted before any recovery ends its incident as
// deleted, not healthy.
func TestDeletedWhileFailingIsNotARecovery(t *testing.T) {
	serviceA := podSig("service-a")
	r := failing(t, serviceA)
	r.remove(serviceA.Entity, 3*time.Minute)

	d := resolveOf(r, serviceA, 3*time.Minute)

	assert.Equal(t, ReasonDeletedWhileFailing, d.Reason)
	assert.Equal(t, serviceA.Entity, d.Incident.DeletedFailing)
}

// An object that recovered and was deleted during the resolve hold
// recovered first: the reason stays a recovery, and the resolve says
// it was deleted (Removed) as before.
func TestDeletedAfterRecoveryKeepsTheRecovery(t *testing.T) {
	serviceA := podSig("service-a")
	r := failing(t, serviceA)
	r.clear(at(3*time.Minute), serviceA)
	r.tick(at(3 * time.Minute))
	r.remove(serviceA.Entity, 4*time.Minute)

	d := resolveOf(r, serviceA, 4*time.Minute)

	assert.True(t, strings.HasPrefix(string(d.Reason), "healthy for "),
		string(d.Reason))
	assert.Zero(t, d.Incident.DeletedFailing)
	assert.Contains(t, d.Incident.Removed, serviceA.Entity)
}

// A pod deleted under a workload that lives on is replaced, and a
// failure that was the deletion itself being stuck ends when the
// deletion finishes: both are recoveries.
func TestDeletionThatEndsNothingIsARecovery(t *testing.T) {
	t.Run("replaced pod", func(t *testing.T) {
		r := newRig(t, Config{})
		pod := r.ownedPod("shop", "api")
		s := podSig("api-1")
		s.Entity = pod
		r.raise(at(0), s)
		r.tick(at(0))
		r.tick(at(2 * time.Minute))
		r.remove(pod, 3*time.Minute)

		d := resolveOf(r, s, 3*time.Minute)

		assert.NotEqual(t, ReasonDeletedWhileFailing, d.Reason)
		assert.Zero(t, d.Incident.DeletedFailing)
	})
	t.Run("stuck deletion", func(t *testing.T) {
		serviceA := podSig("service-a")
		serviceA.Mode = detection.ModeStuckDeleting
		r := failing(t, serviceA)
		r.remove(serviceA.Entity, 3*time.Minute)

		d := resolveOf(r, serviceA, 3*time.Minute)

		assert.NotEqual(t, ReasonDeletedWhileFailing, d.Reason)
		assert.Zero(t, d.Incident.DeletedFailing)
	})
}

// A deletion noted when the last failure left is forgotten once the
// incident fails again: what ends it later decides its resolve.
func TestFailingAgainForgetsTheDeletion(t *testing.T) {
	m := NewManager(Config{IDNonce: testNonce}, nil)
	k, f := titleMember("CrashLoopBackOff", detection.ModeCrashLoop)
	p := &Incident{ID: "a",
		Members: map[detection.Key]detection.Finding{k: f}}
	p.Pending.goneFailing = inventory.CoreID("job", "shop", "migrate")
	m.incidents = map[string]*Incident{"a": p}

	m.noteProblem(p, at(0))

	assert.Zero(t, p.Pending.goneFailing)
}

// A failing object deleted and recreated under its name (a hook Job
// replaced by before-hook-creation) that then recovers was not
// deleted for good: its resolve is a recovery.
func TestRecreatedAfterDeletionIsARecovery(t *testing.T) {
	serviceA := podSig("service-a")
	r := failing(t, serviceA)
	r.remove(serviceA.Entity, 3*time.Minute)
	r.clear(at(3*time.Minute), serviceA)
	r.tick(at(3 * time.Minute))
	_, err := r.model.Apply(inventory.Observation{
		Kind: inventory.Observed, Source: "test",
		At: at(4 * time.Minute), Entity: serviceA.Entity,
	})
	assert.NoError(t, err)

	d := resolveOf(r, serviceA, 4*time.Minute)

	assert.NotEqual(t, ReasonDeletedWhileFailing, d.Reason)
	assert.True(t, recoveryReason(d.Reason), string(d.Reason))
	assert.Zero(t, d.Incident.DeletedFailing)
}
