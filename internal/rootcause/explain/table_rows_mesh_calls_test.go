package explain

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	rbacDB = "GET http://db.data:5432/q: 403 RBAC: access denied"
	denyDB = "authorizationpolicy.security.istio.io/data/deny-all"
)

// meshFixture is policyFixture with db's pod in the mesh and the API
// pods failing with text.
func meshFixture(f *fixture, text string) []inventory.EntityID {
	api := policyFixture(f)
	dbPod := inventory.CoreID(kube.KindPod, "data", "db-0")
	proxy := inventory.CoreID(kube.KindContainer, "data",
		"db-0/istio-proxy")
	f.add(proxy)
	f.relate(proxy, inventory.PartOf, dbPod)
	failAPI(f, api, text)
	return api
}

// denyAllPolicy is an AuthorizationPolicy of data that admits nothing.
func denyAllPolicy(f *fixture) inventory.EntityID {
	u := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": "security.istio.io/v1", "kind": "AuthorizationPolicy",
		"spec": map[string]any{}}}
	u.SetName("deny-all")
	u.SetNamespace("data")
	d, _ := kube.NewUnstructuredSchema(
		"security.istio.io", "AuthorizationPolicy").Describe(u)
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: d.ID,
		Attributes: d.Attributes})
	return d.ID
}

var meshCallRowCases = []rowCase{
	{row: RuleMeshPolicyDeniesCall, want: denyDB,
		build: func(f *fixture) inventory.EntityID {
			api := meshFixture(f, rbacDB)
			f.change(denyAllPolicy(f), 1)
			return containerOf(api[0])
		}},
}

func meshBlamed(f *fixture, api []inventory.EntityID) bool {
	c, ok := f.explain().CauseOf(containerOf(api[0]))
	return ok && c.Root.String() == denyDB
}

func TestMeshPolicyNamesTheCallAndProduct(t *testing.T) {
	f := newFixture(t)
	api := meshFixture(f, rbacDB)
	f.change(denyAllPolicy(f), 1)

	c := requireRoot(t, f, containerOf(api[0]), denyDB)

	if c.Mode != ModeDeniesCall+".db:5432.istio" {
		t.Fatalf("mode %q", c.Mode)
	}
}

func TestMeshPolicyUnchangedWithAnOldCallerIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	api := meshFixture(f, rbacDB)
	denyAllPolicy(f)

	if meshBlamed(f, api) {
		t.Fatal("blamed a policy that always stood")
	}
}

func TestMeshPolicyBlocksAChangedCaller(t *testing.T) {
	f := newFixture(t)
	api := meshFixture(f, rbacDB)
	denyAllPolicy(f)
	f.change(inventory.CoreID(kube.KindDeployment, "shop", "api"), 1,
		"spec.template.spec.serviceAccountName")

	c, ok := f.explain().CauseOf(containerOf(api[0]))

	if !ok || (c.Root.String() != denyDB &&
		c.Root.Kind != kube.KindDeployment) {
		t.Fatalf("root %v", c.Root)
	}
}

func TestMeshPolicyNeedsItsOwnKindOfFailure(t *testing.T) {
	for _, text := range []string{
		"dial tcp db.data:5432: i/o timeout",
		"GET http://db.data:5432/q: status 403",
		"GET http://other:5432/q: 403 RBAC: access denied",
	} {
		f := newFixture(t)
		api := meshFixture(f, text)
		f.change(denyAllPolicy(f), 1)

		if meshBlamed(f, api) {
			t.Fatalf("blamed Istio for %q", text)
		}
	}
}

func TestMeshPolicyIsNotJudgedWithAKindOutOfSight(t *testing.T) {
	f := newFixture(t)
	api := meshFixture(f, rbacDB)
	f.change(denyAllPolicy(f), 1)
	s := f.snapshot()
	s.Verifiable = func(k inventory.Kind) bool {
		return k != "authorizationpolicy"
	}

	c, ok := Explain(s).CauseOf(containerOf(api[0]))

	if ok && c.Root.String() == denyDB {
		t.Fatal("judged policies it cannot see")
	}
}
