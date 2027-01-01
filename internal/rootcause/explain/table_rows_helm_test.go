package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// helmRowCases cover the Helm release rows.
var helmRowCases = []rowCase{
	{row: RuleHelmReleaseFailed, build: func(f *fixture) inventory.EntityID {
		pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
		return containerOf(pods[0])
	}, want: "helmrelease/shop/service-b"},
	{row: RuleHelmReleaseWaited, build: func(f *fixture) inventory.EntityID {
		release := kube.HelmReleaseID("shop", "service-b")
		pods := f.workload("shop", "service-b", 1)
		f.setAttrs(pods[0], attrs{kube.AttrCreated: inventory.Time(t0)})
		f.relate(inventory.CoreID(kube.KindDeployment, "shop",
			"service-b"), inventory.DeployedBy, release)
		f.fail(pods[0], detection.ModePendingPull, failingH, 5, "")
		f.fail(release, detection.ModeHelmReleaseFailed, failingH, 6, "")
		return release
	}, want: "pod/shop/service-b-1-0"},
}

// helmCase deploys release service-b in shop with Deployment service-b,
// whose revision began minutes after t0 and is in mode, and made both
// pods of the Deployment then; they crash from failMinutes after t0.
func helmCase(
	f *fixture, mode detection.Mode, minutes, failMinutes int,
) []inventory.EntityID {
	release := kube.HelmReleaseID("shop", "service-b")
	began := t0.Add(time.Duration(minutes) * time.Minute)
	f.apply(inventory.Observation{Kind: inventory.Observed,
		Entity: release, Attributes: map[string]inventory.Value{
			kube.AttrHelmRevisionCreated: inventory.Time(began),
			kube.AttrHelmStatusSince:     inventory.Time(began)}})
	f.fail(release, mode, failingH, minutes, "")
	pods := f.workload("shop", "service-b", 2)
	f.relate(inventory.CoreID(kube.KindDeployment, "shop", "service-b"),
		inventory.DeployedBy, release)
	for _, pod := range pods {
		f.setAttrs(pod, attrs{kube.AttrCreated: inventory.Time(began)})
		f.fail(containerOf(pod), detection.ModeCrashLoop, failingH,
			failMinutes, "panic: missing key DB_URL")
	}
	return pods
}

// TestHelmReleaseIsPossibleUnlessTheChangeNamesIt checks the certainty
// of the release: possible from the marks alone, likely or better when
// the workload's change was made by the release.
func TestHelmReleaseIsPossibleUnlessTheChangeNamesIt(t *testing.T) {
	f := newFixture(t)
	pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
	c := requireCause(t, f.explain(), containerOf(pods[0]),
		"helmrelease/shop/service-b")
	if c.Confidence >= ConfidenceLikely {
		t.Fatalf("unclaimed release scored %.2f, want possible",
			c.Confidence)
	}

	f = newFixture(t)
	pods = helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "service-b")
	f.changes[deployment] = append(f.changes[deployment], inventory.Change{
		Entity: deployment, At: t0.Add(2 * time.Minute),
		App: "helm/service-b", Fields: []inventory.FieldChange{
			{Path: "spec.template.spec.containers[app].image",
				After: "x"}}})
	c = requireCause(t, f.explain(), containerOf(pods[0]),
		"helmrelease/shop/service-b")
	if rootcause.LevelOf(c.Confidence) == rootcause.LevelPossible {
		t.Fatalf("claimed release scored %.2f, want at least likely",
			c.Confidence)
	}
}

// TestHelmReleaseThatChangedNothingIsNotBlamed: a revision that failed
// on a hook without changing the Deployment or making its pods did not
// break them.
func TestHelmReleaseThatChangedNothingIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
	for _, pod := range pods {
		f.setAttrs(pod, attrs{kube.AttrCreated: inventory.Time(t0)})
	}
	if c, ok := f.explain().CauseOf(containerOf(pods[0])); ok &&
		c.Root.Kind == kube.KindHelmRelease {
		t.Fatalf("release that changed nothing blamed: %+v", c)
	}
}

// TestHelmReleaseDoesNotExplainEarlierFailures checks a workload that
// was failing before the revision began is not blamed on the release.
func TestHelmReleaseDoesNotExplainEarlierFailures(t *testing.T) {
	f := newFixture(t)
	pods := helmCase(f, detection.ModeHelmReleaseFailed, 6, 1)
	e := f.explain()
	if c, ok := e.CauseOf(containerOf(pods[0])); ok &&
		c.Root.Kind == kube.KindHelmRelease {
		t.Fatalf("release blamed for a failure before it: %+v", c)
	}
}

// TestHealthyHelmReleaseIsNotWalked checks a release in no failing mode
// is neither blamed nor listed as checked.
func TestHealthyHelmReleaseIsNotWalked(t *testing.T) {
	f := newFixture(t)
	pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
	release := kube.HelmReleaseID("shop", "service-b")
	delete(f.findings, release)
	e := f.explain()
	effect := containerOf(pods[0])
	if c, ok := e.CauseOf(effect); ok && c.Root == release {
		t.Fatalf("healthy release blamed: %+v", c)
	}
	for _, area := range e.Areas {
		for _, checked := range area.Trace.Checked[effect] {
			if checked == release {
				t.Fatal("a healthy release is listed as checked")
			}
		}
	}
}

// TestHelmReleaseOfAnotherWorkloadIsNotBlamed checks a failing
// workload whose marks name another release is not linked.
func TestHelmReleaseOfAnotherWorkloadIsNotBlamed(t *testing.T) {
	f := newFixture(t)
	helmCase(f, detection.ModeHelmReleaseFailed, 2, 3)
	other := f.workload("shop", "orders", 1)
	f.fail(containerOf(other[0]), detection.ModeCrashLoop, failingH, 4,
		"panic: boom")
	e := f.explain()
	if c, ok := e.CauseOf(containerOf(other[0])); ok &&
		c.Root.Kind == kube.KindHelmRelease {
		t.Fatalf("release of another workload blamed: %+v", c)
	}
}

// TestHelmReleaseDoesNotExplainMuchLaterFailures checks a workload
// that began failing long after the revision did is not blamed on it.
func TestHelmReleaseDoesNotExplainMuchLaterFailures(t *testing.T) {
	f := newFixture(t)
	f.now = t0.Add(3 * time.Hour)
	pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 150)
	e := f.explain()
	if c, ok := e.CauseOf(containerOf(pods[0])); ok &&
		c.Root.Kind == kube.KindHelmRelease {
		t.Fatalf("release blamed for a much later failure: %+v", c)
	}
}
