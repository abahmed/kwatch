package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// A workload whose own failure another candidate explains hands its
// callers to that candidate; one that changed itself, or whose failure
// nothing else explains, keeps them.
func TestAMiddleServiceYieldsToWhatBreaksIt(t *testing.T) {
	for name, tc := range map[string]struct {
		explained, changed, loaded, yields bool
	}{
		"its failure is explained": {explained: true, yields: true},
		"nothing explains it":      {},
		"it changed itself":        {explained: true, changed: true},
		"its restart loaded an edit": {explained: true, changed: true,
			loaded: true, yields: true},
	} {
		f := newFixture(t)
		db := f.workload("shop", "db", 1)[0]
		mid := f.workload("shop", "mid", 1)[0]
		front := f.workload("shop", "front", 1)[0]
		middle := inventory.CoreID(kube.KindDeployment, "shop", "mid")
		if tc.changed {
			f.change(middle, 0, "spec.template.spec.containers[app].args")
		}
		upstream := []inventory.EntityID{db}
		if tc.explained {
			upstream = append(upstream, mid)
		}
		cause := candidateOf(inventory.CoreID(kube.KindDeployment, "shop",
			"db"), Row{Name: RuleRollout}, "", upstream...)
		if tc.loaded {
			how := cause.c.covers[mid]
			how.match.causeMode = ModeLoadedByRestart
			cause.c.covers[mid] = how
		}
		got := newView(f.snapshot()).yieldToUpstream([]scored{
			candidateOf(middle, Row{Name: RuleCalledServiceBackendsFailing},
				"", front), cause})

		if yielded := len(got) == 1; yielded != tc.yields {
			t.Errorf("%s: yielded = %v", name, yielded)
		}
		_, covered := got[len(got)-1].c.covers[front]
		if covered != tc.yields {
			t.Errorf("%s: the cause covers the caller = %v", name, covered)
		}
	}
}

// labelsOf sets the pod labels a workload or its release record makes.
func labelsOf(f *fixture, id inventory.EntityID, labels string) {
	f.setAttrs(id, attrs{kube.AttrTemplateLabels: inventory.Text(labels)})
}

// A workload whose release before the last one had the labels a Service
// selects by left that Service, also when the edit itself was not seen.
func TestAReleaseThatDroppedTheLabelIsReadFromItsRecords(t *testing.T) {
	for name, tc := range map[string]struct {
		before, now string
		left        bool
	}{
		"dropped":   {"app=web,tier=web", "app=web", true},
		"still has": {"app=web,tier=web", "app=web,tier=web", false},
		"never had": {"app=web", "app=web", false},
	} {
		f := newFixture(t)
		web := inventory.CoreID(kube.KindDeployment, "shop", "web")
		record := inventory.CoreID(kube.KindReplicaSet, "shop", "web-1")
		service := inventory.CoreID(kube.KindService, "shop", "web")
		f.setAttrs(service, attrs{
			kube.AttrSelector: inventory.Text("tier=web")})
		labelsOf(f, web, tc.now)
		labelsOf(f, record, tc.before)
		f.relate(record, inventory.OwnedBy, web)
		f.change(web, 0, "spec.template")

		if got := newView(f.snapshot()).stoppedBacking(
			web, service); got != tc.left {
			t.Errorf("%s: left the Service = %v", name, got)
		}
	}
}

// A failure first seen when kwatch started is dated by its pod: a release
// of an hour ago still explains the pod it made, not one made long after.
func TestHelmReleaseExplainsAFailureSeenAtStart(t *testing.T) {
	for minutes, blamed := range map[int]bool{3: true, 150: false} {
		f := newFixture(t)
		f.now = t0.Add(3 * time.Hour)
		pods := helmCase(f, detection.ModeHelmReleaseFailed, 2, 170)
		for _, pod := range pods {
			f.setAttrs(pod, attrs{kube.AttrCreated: inventory.Time(
				t0.Add(time.Duration(minutes) * time.Minute))})
		}
		s := f.snapshot()
		s.Started = t0.Add(170 * time.Minute)
		c, ok := Explain(s).CauseOf(containerOf(pods[0]))
		got := ok && c.Root.Kind == kube.KindHelmRelease
		if got != blamed {
			t.Errorf("pod made at %d min: release blamed = %v", minutes, got)
		}
	}
}

// A release whose pods cannot reach something in the cluster is not
// stated while the Services are unreadable, unless its revisions or
// values prove it.
func TestAReleaseIsHeldWhenWhatItsPodsCallIsUnreadable(t *testing.T) {
	proof := []Contribution{{Code: rootcause.ProofNewRevisionFails,
		Weight: 0.15}}
	for name, tc := range map[string]struct {
		text  string
		got   []Contribution
		blind bool
	}{
		"a Service by its short name": {
			text: "error: cannot connect to db:8080", blind: true},
		"proved by its revisions": {
			text: "error: cannot connect to db:8080", got: proof},
		"an outside host": {
			text: "error: cannot connect to api.example.com:443"},
		"a bad flag": {text: "fatal: unknown flag --cache-mb"},
	} {
		f := newFixture(t)
		pod := f.workload("shop", "api", 1)[0]
		f.failError(pod, detection.ModeCrashLoop, tc.text)
		v := newView(hide(f.snapshot(), kube.KindService))
		release := candidateOf(inventory.CoreID(kube.KindDeployment, "shop",
			"api"), Row{Name: RuleRollout}, "", pod)
		if got := v.blindToHiddenUpstream(
			release.c, tc.got, 0.8); got != tc.blind {
			t.Errorf("%s: held = %v", name, got)
		}
	}
}

// An edited role says nothing about an account while the bindings that
// would tie the two are unreadable.
func TestAnEditedRoleNeedsItsBindings(t *testing.T) {
	f := newFixture(t)
	pod := f.workload("shop", "api", 1)[0]
	v := newView(hide(f.snapshot(), "rolebinding"))
	for kind, blind := range map[inventory.Kind]bool{
		"clusterrole": true, "role": true, "clusterrolebinding": false} {
		c := candidateOf(inventory.CoreID(kind, "", "operator"),
			Row{Name: "rbac-change"}, "", pod)
		if got := v.blindToHiddenUpstream(c.c, nil, 0.8); got != blind {
			t.Errorf("%s: held = %v, want %v", kind, got, blind)
		}
	}
}
