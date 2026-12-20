package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// hide makes the snapshot unable to see the kinds, as when the
// permission to list them is missing.
func hide(s Snapshot, kinds ...inventory.Kind) Snapshot {
	s.Verifiable = func(kind inventory.Kind) bool {
		for _, hidden := range kinds {
			if kind == hidden {
				return false
			}
		}
		return true
	}
	return s
}

// requireNoted fails unless a stated cause for effect is absent or
// below the floor, and the area names what could not be seen.
func requireNoted(
	t *testing.T, e Explanation, effect inventory.EntityID, want string,
) {
	t.Helper()
	if c, ok := e.CauseOf(effect); ok {
		t.Fatalf("%s blamed on %s (%s) with %v unreadable", effect,
			c.Root, c.Row, want)
	}
	for _, area := range e.Areas {
		for _, name := range area.Unverified {
			if name == want {
				return
			}
		}
	}
	t.Fatalf("areas = %+v, want %q noted", e.Areas, want)
}

// quotaRollout rolls api out with a changed template and fails its
// Deployment with a quota refusal.
func quotaRollout(f *fixture) inventory.EntityID {
	f.workload("shop", "api", 2)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.change(deployment, 1, "spec.template")
	text := `pods "api-1-" is forbidden: failed quota: compute-quota: ` +
		`must specify limits.cpu`
	f.fail(deployment, detection.ModeReplicaFailure, failingH, 2, text)
	// The ReplicaSet fails too: the Deployment covers it as its owner.
	f.fail(inventory.CoreID(kube.KindReplicaSet, "shop", "api-1"),
		detection.ModeFailedCreate, failingH, 2, text)
	return deployment
}

func TestHiddenKindNamedByTheErrorsIsNotedNotBlamedOnTheRollout(t *testing.T) {
	visible := newFixture(t)
	effect := quotaRollout(visible)
	if _, ok := visible.explain().CauseOf(effect); !ok {
		t.Fatal("with everything readable the rollout is the cause")
	}
	f := newFixture(t)
	effect = quotaRollout(f)
	e := Explain(hide(f.snapshot(), kube.KindQuota))
	requireNoted(t, e, effect, "resource quotas")
	requireNoted(t, e, inventory.CoreID(kube.KindReplicaSet, "shop",
		"api-1"), "resource quotas")
}

func TestHiddenWebhookNamedByTheErrorsIsNotedNotBlamedOnTheRollout(
	t *testing.T,
) {
	f := newFixture(t)
	f.workload("shop", "api", 2)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.change(deployment, 1, "spec.template")
	f.fail(deployment, detection.ModeReplicaFailure, failingH, 2,
		`Internal error occurred: failed calling webhook `+
			`"image-guard.example.com": context deadline exceeded`)
	e := Explain(hide(f.snapshot(), kube.KindValidatingHook))
	requireNoted(t, e, deployment, "validating webhooks")
}

func TestHiddenReleaseOfARolloutIsNotedNotBlamedOnTheWorkload(
	t *testing.T,
) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	release := inventory.CoreID(kube.KindHelmRelease, "shop", "api")
	f.relate(deployment, inventory.DeployedBy, release)
	f.change(deployment, 1, "spec.template")
	for _, pod := range pods {
		f.fail(containerOf(pod), detection.ModeCrashLoop, failingH, 2,
			"exit code 1")
	}
	e := Explain(hide(f.snapshot(), kube.KindHelmRelease))
	requireNoted(t, e, containerOf(pods[0]), "helm releases")
}

func TestHiddenWebhookOfAnInjectedImageIsNotedNotBlamedOnTheRegistry(
	t *testing.T,
) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 2)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.observe(deployment, map[string]inventory.Value{
		kube.AttrTemplateImages: inventory.Text("registry.example/api:1")})
	for _, pod := range pods {
		image := inventory.CoreID(kube.KindImage, "",
			"registry.example/sidecar:9")
		f.relate(pod, inventory.Pulls, image)
		f.relate(containerOf(pod), inventory.Pulls, image)
		f.note(pod, "failed to authorize: 401 Unauthorized")
		f.fail(containerOf(pod), "ImagePull", failingH, 2, "")
	}
	e := Explain(hide(f.snapshot(), kube.KindMutatingWebhook))
	requireNoted(t, e, containerOf(pods[0]), "mutating webhooks")
}

func TestHiddenCallKindsLeaveAPrivateAddressUnblamed(t *testing.T) {
	cases := map[string]bool{
		"10.96.4.7:5432":         true,
		"100.64.1.9:80":          true,
		"[fd00::1]:80":           true,
		"db.corp.example:5432":   false,
		"52.1.2.3:443":           false,
		"10.96.4.7.corp.example": false,
	}
	for name, want := range cases {
		id := inventory.CoreID(KindExternalEndpoint, "", name)
		if got := privateEndpoint(id); got != want {
			t.Errorf("privateEndpoint(%s) = %v, want %v", name, got, want)
		}
	}
	if privateEndpoint(inventory.CoreID(kube.KindService, "", "10.0.0.1")) {
		t.Error("only an external endpoint reads as an address")
	}
}

func TestHiddenCallKindsLeaveALoggedDependencyUnblamed(t *testing.T) {
	f := newFixture(t)
	effect := crashOn(f, "shop", "api", dotnetCacheLine)
	requireCause(t, f.explain(), effect, "deployment/shop/api")
	e := Explain(hide(f.snapshot(), kube.KindService))
	requireNoted(t, e, effect, "services")
	e = Explain(hide(f.snapshot(), kube.KindEndpointSlice))
	requireNoted(t, e, effect, "endpoint slices")
}

func TestHiddenEventsLeaveARefusedRolloutUnblamed(t *testing.T) {
	f := newFixture(t)
	f.workload("shop", "api", 2)
	deployment := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.change(deployment, 1, "spec.template")
	f.fail(deployment, detection.ModeReplicaFailure, failingH, 2, "")
	if _, ok := f.explain().CauseOf(deployment); !ok {
		t.Fatal("with events readable the rollout is the cause")
	}
	e := Explain(hide(f.snapshot(), kube.KindEvent))
	requireNoted(t, e, deployment, "events")
}
