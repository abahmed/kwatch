package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const certGroup = "cert-manager.io"

var corpIssuer = inventory.NewEntityID(certGroup, "clusterissuer", "",
	"corp")

// certOf is a Certificate of ns that makes Secret name and is issued by
// issuer, failing when failing is set.
func certOf(
	f *fixture, ns, name string, issuer inventory.EntityID, failing bool,
) inventory.EntityID {
	cert := inventory.NewEntityID(certGroup, "certificate", ns, name)
	f.add(cert)
	f.relate(cert, inventory.Produces,
		inventory.CoreID(kube.KindSecret, ns, name))
	if !issuer.IsZero() {
		f.relate(cert, inventory.References, issuer)
	}
	if failing {
		f.fail(cert, "Condition.Ready", failingH, 1, "issuer is not ready")
	}
	return cert
}

// podsWaiting is a workload whose pods cannot start for want of the
// Secret name, which does not exist.
func podsWaiting(f *fixture, ns, app, secret string) inventory.EntityID {
	pods := f.workload(ns, app, 2)
	for _, pod := range pods {
		f.relate(pod, inventory.References,
			inventory.CoreID(kube.KindSecret, ns, secret))
		f.fail(containerOf(pod), "CreateError.Config", failingH, 2,
			"secret \""+secret+"\" not found")
	}
	return containerOf(pods[0])
}

// issuerChain is two workloads waiting for the Secrets of two
// Certificates of one issuer; the issuer fails when failing is set.
func issuerChain(f *fixture, failing bool) []inventory.EntityID {
	f.add(corpIssuer)
	if failing {
		f.fail(corpIssuer, "Condition.Ready", failingH, 1,
			"account not registered")
	}
	certOf(f, "shop", "db-tls", corpIssuer, true)
	certOf(f, "shop", "web-tls", corpIssuer, true)
	return []inventory.EntityID{podsWaiting(f, "shop", "api", "db-tls"),
		podsWaiting(f, "shop", "web", "web-tls")}
}

var toolChainRowCases = []rowCase{
	{row: RuleToolDependencyFailing,
		want: "clusterissuer.cert-manager.io//corp",
		build: func(f *fixture) inventory.EntityID {
			return issuerChain(f, true)[0]
		}},
	{row: RuleToolDependencyMissing,
		want: "clusterissuer.cert-manager.io//corp",
		build: func(f *fixture) inventory.EntityID {
			cert := certOf(f, "shop", "db-tls", corpIssuer, false)
			f.fail(cert, "Condition.Ready", failingH, 1,
				"Issuing certificate as Secret does not exist")
			return podsWaiting(f, "shop", "api", "db-tls")
		}},
	{row: RuleToolNamesObject,
		want: "helmchart.source.toolkit.fluxcd.io/shop/shop-web",
		build: func(f *fixture) inventory.EntityID {
			return releaseOfChart(f, "HelmChart 'shop/shop-web' is not "+
				"ready: no 'web' chart with version 9 found")
		}},
	{row: RuleToolNamesObject, want: abortedBy,
		build: func(f *fixture) inventory.EntityID {
			return abortedRollout(f, smokeFailed)
		}},
}

const (
	abortedBy   = "analysisrun.argoproj.io/shop/web-7d9-2-1"
	smokeFailed = "metric \"smoke\" assessed Failed due to failed (1) > " +
		"failureLimit (0)"
)

// abortedRollout is an Argo Rollout whose failure repeats, in a longer
// message, what its AnalysisRun reports.
func abortedRollout(f *fixture, reported string) inventory.EntityID {
	run := inventory.NewEntityID("argoproj.io", "analysisrun", "shop",
		"web-7d9-2-1")
	rollout := inventory.NewEntityID("argoproj.io", "rollout", "shop", "web")
	f.add(run)
	f.add(rollout)
	f.fail(run, "Condition.Ready", failingH, 1, reported)
	f.fail(rollout, "Condition.Ready", failingH, 2,
		"RolloutAborted: aborted update to revision 2: "+reported)
	return rollout
}

// Two objects that repeat a short, common phrase have nothing to do with
// each other.
func TestToolObjectIsNotBlamedForACommonPhrase(t *testing.T) {
	f := newFixture(t)
	rollout := abortedRollout(f, "not ready")
	for _, area := range f.explain().Areas {
		for _, cause := range area.Causes {
			if cause.Row == RuleToolNamesObject {
				t.Fatalf("%s blamed on %s", rollout, cause.Root)
			}
		}
	}
}

// releaseOfChart is a Flux HelmRelease that fails with message, next to
// a HelmChart that fails.
func releaseOfChart(f *fixture, message string) inventory.EntityID {
	chart := inventory.NewEntityID("source.toolkit.fluxcd.io",
		"helmchart", "shop", "shop-web")
	release := inventory.NewEntityID("helm.toolkit.fluxcd.io",
		"helmrelease", "shop", "web")
	f.add(chart)
	f.add(release)
	f.fail(chart, "Condition.Ready", failingH, 1, "no 'web' chart found")
	f.fail(release, "Condition.Ready", failingH, 2, message)
	return release
}

// A tool object whose failure names no other object is not explained by
// one that fails next to it.
func TestToolObjectIsNotBlamedUnlessNamed(t *testing.T) {
	f := newFixture(t)
	release := releaseOfChart(f, "install retries exhausted")
	if c, ok := f.explain().CauseOf(release); ok &&
		c.Root.Kind == "helmchart" {
		t.Fatalf("unnamed chart blamed: %+v", c)
	}
}

// Pods, their missing Secrets and two failing Certificates share one
// root: the issuer that fails.
func TestSharedIssuerIsTheOneRoot(t *testing.T) {
	f := newFixture(t)
	effects := issuerChain(f, true)
	e := f.explain()
	for _, effect := range effects {
		requireCause(t, e, effect, "clusterissuer.cert-manager.io//corp")
	}
	if got := causes(e); len(got) != 1 {
		t.Fatalf("causes = %v, want only the issuer", got)
	}
}

// A custom resource reports a failing condition as Degraded: the
// issuer is the shared root all the same.
func TestDegradedIssuerIsTheOneRoot(t *testing.T) {
	f := newFixture(t)
	effects := issuerChain(f, false)
	f.fail(corpIssuer, "NotReconciling", degradedH, 1,
		"account not registered")
	e := f.explain()
	for _, effect := range effects {
		requireCause(t, e, effect, "clusterissuer.cert-manager.io//corp")
	}
	if got := causes(e); len(got) != 1 {
		t.Fatalf("causes = %v, want only the issuer", got)
	}
}

func TestToolDependencyNeedsItsOwnFailure(t *testing.T) {
	tests := []struct {
		name  string
		build func(f *fixture) inventory.EntityID
		want  string
	}{
		{"healthy issuer leaves the Certificate", func(
			f *fixture,
		) inventory.EntityID {
			return issuerChain(f, false)[0]
		}, "certificate.cert-manager.io/shop/db-tls"},
		{"failing issuer the Certificate does not name",
			func(f *fixture) inventory.EntityID {
				f.add(corpIssuer)
				f.fail(corpIssuer, "Condition.Ready", failingH, 1, "")
				certOf(f, "shop", "db-tls", inventory.EntityID{}, true)
				return podsWaiting(f, "shop", "api", "db-tls")
			}, "certificate.cert-manager.io/shop/db-tls"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			effect := tt.build(f)
			requireCause(t, f.explain(), effect, tt.want)
		})
	}
}

// A store that fails explains the ExternalSecrets that name it, and a
// source the Kustomizations that read it, with no pod involved.
func TestToolDependencyExplainsToolObjects(t *testing.T) {
	tests := []struct {
		name         string
		cause, other inventory.EntityID
	}{
		{"cluster secret store",
			inventory.NewEntityID("external-secrets.io",
				"clustersecretstore", "", "vault"),
			inventory.NewEntityID("external-secrets.io", "externalsecret",
				"shop", "db-creds")},
		{"git repository",
			inventory.NewEntityID("source.toolkit.fluxcd.io",
				"gitrepository", "flux-system", "apps"),
			inventory.NewEntityID("kustomize.toolkit.fluxcd.io",
				"kustomization", "flux-system", "shop")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.add(tt.cause, tt.other)
			f.relate(tt.other, inventory.References, tt.cause)
			f.fail(tt.cause, "Condition.Ready", failingH, 1, "")
			f.fail(tt.other, "Condition.Ready", failingH, 2, "")
			requireCause(t, f.explain(), tt.other, tt.cause.String())
		})
	}
}
