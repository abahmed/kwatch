package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func scale(before, after string) inventory.Change {
	return inventory.Change{Fields: []inventory.FieldChange{{
		Path: "replicas", Before: before, After: after,
	}}}
}

// An autoscaler adding replicas after a bad rollout neither changes the
// blamed change, nor the digest, nor is it named as the fix.
func TestManagerAutoscalerAfterBadRolloutIsNotNews(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	serviceA.Health = detection.Failing
	deploy := entity(kube.KindDeployment, "service-a")
	rollout := image("service-a:v1", "service-a:v2")
	rollout.Entity, rollout.At = deploy, at(-30*time.Second)
	c := r.cause(serviceA.Entity, deploy, "rollout of service-a:v2 crashes")
	c.Changes = []inventory.Change{rollout}
	r.rule.causes[serviceA.Entity] = c
	announced(t, r, serviceA)
	before := r.only()
	require.NotNil(t, before.Cause.Change)

	autoscale := scale("2", "6")
	autoscale.Entity, autoscale.At = deploy, at(2*time.Minute)
	c.Changes = []inventory.Change{rollout, autoscale}
	r.rule.causes[serviceA.Entity] = c
	r.apply(at(2*time.Minute), detection.Changed, serviceA)

	wantNone(t, r.tick(at(3*time.Minute)))
	after := r.of(deploy)
	assert.Equal(t, before.Digest, after.Digest)
	assert.Equal(t, rollout.At, after.Cause.Change.At)
}

func TestResolveDoesNotNameAnAutoscalerAsTheFix(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	r.change(serviceA.Entity, -30*time.Second, image("service-a:v1",
		"service-a:v2"))
	r.change(serviceA.Entity, 2*time.Minute, scale("2", "6"))
	failOnce(r, serviceA, 0, 4*time.Minute)

	got := r.of(serviceA.Entity)
	assert.Nil(t, got.FixedBy, "a scale is not a fix")
	assert.Equal(t, FixNone, got.Fix)
}

// A cause that names the incident's own root, and nothing it does not
// already report, is not news: the first victim joining does not
// re-send the announcement.
func TestManagerCauseNamingTheAnnouncedRootIsNotNews(t *testing.T) {
	r := newRig(t, Config{})
	hook := sig(entity(kube.KindValidatingHook, "policy"),
		"WebhookNoEndpoints", detection.Critical)
	hook.Health = detection.Failing
	announced(t, r, hook)

	victim := podSig("orders")
	r.cause(victim.Entity, hook.Entity, "webhook rejects pod creation")
	r.raise(at(2*time.Minute), victim)
	got := r.of(hook.Entity)
	require.NotNil(t, got.Cause, "the victim brings the cause")
	wantNone(t, r.tick(at(3*time.Minute)))
}

// The resolve waits out a hold after the recovery. A change that lands
// during the hold came after the failure ended: it is not named as the
// fix. One made while it was failing is.
func TestResolveNamesOnlyAChangeMadeBeforeTheRecovery(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.observe(serviceA.Entity)
	r.change(serviceA.Entity, 5*time.Minute, image("service-a:v2", "service-a:v3"))
	failOnce(r, serviceA, 0, 4*time.Minute)

	got := r.of(serviceA.Entity)
	require.Equal(t, Resolved, got.State)
	assert.Nil(t, got.FixedBy, "a deploy after the recovery is no fix")
	assert.Equal(t, FixNone, got.Fix)

	fixed := newRig(t, Config{})
	fixed.observe(serviceA.Entity)
	fixed.change(serviceA.Entity, 2*time.Minute, image("service-a:v2",
		"service-a:v3"))
	failOnce(fixed, serviceA, 0, 4*time.Minute)

	require.NotNil(t, fixed.of(serviceA.Entity).FixedBy,
		"a deploy while it failed is named")
}
