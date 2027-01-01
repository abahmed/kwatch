package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// controllerPods is a Deployment of one pod labelled as given, in
// namespace ns; failing sets its Unavailable finding.
func controllerPods(
	f *fixture, ns, name, labels string, failing bool,
) inventory.EntityID {
	pods := f.workload(ns, name, 1)
	f.observe(pods[0], map[string]inventory.Value{
		kube.AttrLabels: inventory.Text(labels)})
	deployment := inventory.CoreID(kube.KindDeployment, ns, name)
	if failing {
		f.fail(deployment, detection.ModeUnavailable, failingH, 1,
			"0 of 1 replicas are ready")
	}
	return deployment
}

var toolControllerRowCases = []rowCase{
	{row: RuleToolControllerDown,
		want: "deployment/cert-manager/cert-manager",
		build: func(f *fixture) inventory.EntityID {
			controllerPods(f, "cert-manager", "cert-manager",
				"app.kubernetes.io/name=cert-manager", true)
			certOf(f, "shop", "db-tls", inventory.EntityID{}, true)
			return podsWaiting(f, "shop", "api", "db-tls")
		}},
}

// A Certificate that fails while the pods of the tool's controller
// fail is explained by the controller, and so are the pods that wait for
// what it makes.
func TestToolControllerDownIsTheCause(t *testing.T) {
	tests := []struct {
		name       string
		labels     string
		controller bool
		want       string
	}{
		{"controller named by label and failing",
			"app.kubernetes.io/name=cert-manager", true,
			"deployment/cert-manager/cert-manager"},
		{"controller named by instance",
			"app.kubernetes.io/instance=cert-manager", true,
			"deployment/cert-manager/cert-manager"},
		{"controller healthy", "app.kubernetes.io/name=cert-manager",
			false, "certificate.cert-manager.io/shop/db-tls"},
		{"failing workload of another project",
			"app.kubernetes.io/name=ingress", true,
			"certificate.cert-manager.io/shop/db-tls"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			controllerPods(f, "cert-manager", "cert-manager", tt.labels,
				tt.controller)
			certOf(f, "shop", "db-tls", inventory.EntityID{}, true)
			effect := podsWaiting(f, "shop", "api", "db-tls")
			requireCause(t, f.explain(), effect, tt.want)
		})
	}
}

// An object that is fine has nothing for the controller to explain.
func TestToolControllerNeedsAFailingObject(t *testing.T) {
	f := newFixture(t)
	controllerPods(f, "cert-manager", "cert-manager",
		"app.kubernetes.io/name=cert-manager", true)
	cert := certOf(f, "shop", "db-tls", inventory.EntityID{}, false)
	e := f.explain()
	if c, ok := e.CauseOf(cert); ok && c.Row == RuleToolControllerDown {
		t.Fatalf("healthy %s blamed on %s", cert, c.Root)
	}
}

// externalSecretOf is a failing ExternalSecret of ns that makes the
// Secret of its own name, failing since minutes after t0.
func externalSecretOf(
	f *fixture, ns, name string, minutes int,
) inventory.EntityID {
	id := inventory.NewEntityID("external-secrets.io", "externalsecret",
		ns, name)
	f.add(id)
	f.relate(id, inventory.Produces,
		inventory.CoreID(kube.KindSecret, ns, name))
	f.fail(id, "Condition.Ready", failingH, minutes,
		"could not get secret data from provider")
	return id
}

// A failing helper of the tool's release (a certificate helper) that
// shares only the release label is not the controller: the named
// controller, healthy, reconciles the tool's objects.
func TestToolControllerIgnoresReleaseSiblings(t *testing.T) {
	f := newFixture(t)
	controllerPods(f, "secrets-system", "operator",
		"app.kubernetes.io/name=external-secrets,"+
			"app.kubernetes.io/instance=external-secrets", false)
	helper := controllerPods(f, "secrets-system", "cert-helper",
		"app.kubernetes.io/name=cert-helper,"+
			"app.kubernetes.io/instance=external-secrets", true)
	secret := externalSecretOf(f, "app-a", "credentials", 1)
	e := f.explain()
	if c, ok := e.CauseOf(secret); ok && c.Root == helper {
		t.Fatalf("%s blamed on the release sibling %s (%s)", secret,
			helper, c.Row)
	}
}
