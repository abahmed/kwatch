package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var producerID = inventory.NewEntityID("external-secrets.io",
	"externalsecret", "shop", "db-creds")

// producerCase is two pods of api that cannot start for want of Secret
// db-creds, which does not exist, next to the ExternalSecret that should
// make it, failing when failing is set.
func producerCase(f *fixture, failing bool) inventory.EntityID {
	f.add(producerID)
	f.relate(producerID, inventory.Produces,
		inventory.CoreID(kube.KindSecret, "shop", "db-creds"))
	if failing {
		f.fail(producerID, "Condition.Ready", failingH, 1,
			"could not get secret data from provider")
	}
	return usesCase(f, kube.KindSecret, false)
}

var toolRowCases = []rowCase{
	{row: RuleProducerFailing,
		want: "externalsecret.external-secrets.io/shop/db-creds",
		build: func(f *fixture) inventory.EntityID {
			return producerCase(f, true)
		}},
}

// A maker that reports nothing wrong is not blamed: the Secret's absence
// stays the cause.
func TestProducerNeedsItsOwnFailure(t *testing.T) {
	f := newFixture(t)
	effect := producerCase(f, false)
	c, ok := f.explain().CauseOf(effect)
	if !ok || c.Row != RuleConfigMissingOrChanged {
		t.Fatalf("cause = %+v, want %s", c, RuleConfigMissingOrChanged)
	}
}

// A Secret that exists was made: its maker failing since then does not
// explain a pod that cannot read a key from it.
func TestProducerNotBlamedForAnExistingSecret(t *testing.T) {
	f := newFixture(t)
	f.add(producerID)
	f.relate(producerID, inventory.Produces,
		inventory.CoreID(kube.KindSecret, "shop", "db-creds"))
	f.fail(producerID, "Condition.Ready", failingH, 1, "")
	effect := usesCase(f, kube.KindSecret, true)
	if c, ok := f.explain().CauseOf(effect); ok &&
		c.Row == RuleProducerFailing {
		t.Fatalf("row %s blamed %s", c.Row, c.Root)
	}
}

// A maker that reports its failure after the pods began to wait is
// still the cause: the Secret's absence is only what it left.
func TestProducerBeatsMissingSecretWhenItReportsLate(t *testing.T) {
	f := newFixture(t)
	f.add(producerID)
	f.relate(producerID, inventory.Produces,
		inventory.CoreID(kube.KindSecret, "shop", "db-creds"))
	f.fail(producerID, "Condition.Ready", degradedH, 6, "key not found")
	effect := usesCase(f, kube.KindSecret, false)
	f.fail(inventory.CoreID(kube.KindDeployment, "shop", "api"),
		detection.ModeUnavailable, failingH, 3, "0 of 2 replicas are ready")
	c, ok := f.explain().CauseOf(effect)
	if !ok || c.Root != producerID {
		t.Fatalf("cause = %+v, want %s", c, producerID)
	}
}

// A reference that names a kind and no group is not dangling when the
// kind exists in a group: the object is there, its group was left out.
func TestReferenceWithoutGroupIsNotMissing(t *testing.T) {
	bare := inventory.NewEntityID("", "widget", "shop", "w")
	real := inventory.NewEntityID("example.com", "widget", "shop", "w")
	f := newFixture(t)
	f.add(real)
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.relate(pod, inventory.References, bare)
		f.fail(containerOf(pod), "CreateError.Config", failingH, 2,
			"widget w is not ready")
	}
	c, ok := f.explain().CauseOf(containerOf(pods[0]))
	if ok && c.Root == bare {
		t.Fatalf("blamed %s as missing, but %s exists", bare, real)
	}
}

// A reference that names no group and no object of the kind stays
// missing: nothing resolves it.
func TestReferenceWithoutGroupMissingStaysMissing(t *testing.T) {
	bare := inventory.NewEntityID("", "widget", "shop", "w")
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.relate(pod, inventory.References, bare)
		f.fail(containerOf(pod), "CreateError.Config", failingH, 2,
			"widget w is not ready")
	}
	c, ok := f.explain().CauseOf(containerOf(pods[0]))
	if !ok || c.Root != bare {
		t.Fatalf("cause = %+v, want %s", c, bare)
	}
}

// A maker that points at an object that does not exist leaves the
// Secret's absence a candidate: the missing object may be the reason.
func TestProducerWithMissingDependencyIsNotFailingForTheSecret(t *testing.T) {
	secret := inventory.CoreID(kube.KindSecret, "shop", "db-creds")
	f := newFixture(t)
	producerCase(f, true)
	if !newView(f.snapshot()).producerFailing(secret) {
		t.Fatal("a failing maker with every dependency present must count")
	}
	f.relate(producerID, inventory.References, inventory.NewEntityID(
		"external-secrets.io", "secretstore", "shop", "vault"))
	if newView(f.snapshot()).producerFailing(secret) {
		t.Fatal("a maker whose store does not exist must not count")
	}
}
