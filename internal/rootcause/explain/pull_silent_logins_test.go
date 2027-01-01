package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// silentWorkloads adds two workloads that pull from loginRegistry with
// the named pull Secrets (none when secrets is empty) and fail with the
// back-off only, as when kwatch may not read events. It returns the
// first failing container.
func silentWorkloads(f *fixture, secrets string) inventory.EntityID {
	var first inventory.EntityID
	for _, name := range []string{"newa", "newb"} {
		pod := f.workload("labs", name, 1)[0]
		image := loginRegistry + "/team/" + name + ":1"
		f.pullImage(image, pod)
		if secrets != "" {
			f.observe(pod, map[string]inventory.Value{
				kube.AttrPullSecrets: inventory.Text(secrets)})
		}
		_, message := backoffOnly(image)
		f.fail(containerOf(pod), "ImagePull", failingH, 2, message)
		if first.IsZero() {
			first = containerOf(pod)
		}
	}
	return first
}

// Pods that send no login fail in silence beside healthy neighbours
// that log in to the same registry: a missing login explains the
// silence as well as a registry fault does. kwatch says less and
// blames neither, since the refusal that tells them apart is unseen.
func TestPullSilenceWithoutLoginBesideLoginsSparesRegistry(t *testing.T) {
	f := newFixture(t)
	loggedInPeers(f, "regcred")
	effect := silentWorkloads(f, "")
	failingFor(f, 4*PullReasonWait)
	c, ok := f.explain().CauseOf(effect)
	if ok && c.Root.Kind == kube.KindRegistry {
		t.Fatalf("silent pulls without a login blamed %s", c.Root)
	}
	if ok && c.Row == pullWithoutSecretRow.Name {
		t.Fatalf("no refusal was seen, yet %s blamed %s", c.Row, c.Root)
	}
}

// When the failing pods log in as their healthy neighbours do, the
// login tells nothing apart, and the silence of several images still
// blames the registry.
func TestPullSilenceWithLoginBesideLoginsBlamesRegistry(t *testing.T) {
	f := newFixture(t)
	loggedInPeers(f, "regcred")
	effect := silentWorkloads(f, "regcred")
	failingFor(f, 4*PullReasonWait)
	if !blamesRegistry(f, effect) {
		t.Fatal("silent pulls that log in spared their registry")
	}
}
