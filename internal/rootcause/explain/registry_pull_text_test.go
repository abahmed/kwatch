package explain

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const unreachableRegistry = "registry.kwatch-e2e.invalid"

// registryPullFixture builds n Deployments pulling from one registry;
// text is what each container and pod say about the failed pull.
func registryPullFixture(
	f *fixture, n int, text func(image string) (note, message string),
) inventory.EntityID {
	var first inventory.EntityID
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("service-%d", i)
		image := unreachableRegistry + "/team/" + name + ":1"
		pod := f.workload("shop", name, 1)[0]
		f.relate(containerOf(pod), inventory.Pulls,
			inventory.CoreID(kube.KindImage, "", image))
		note, message := text(image)
		if note != "" {
			f.note(pod, note)
		}
		f.fail(containerOf(pod), "ImagePull", failingH, 2, message)
		if first.IsZero() {
			first = containerOf(pod)
		}
	}
	return first
}

// backoffOnly is what survives in a real cluster: the kubelet's
// repeated "Failed" events overwrite the detailed pull error, and the
// container only reports the back-off.
func backoffOnly(image string) (string, string) {
	return "Error: ImagePullBackOff",
		fmt.Sprintf("Back-off pulling image %q", image)
}

func detailedPull(image string) (string, string) {
	err := fmt.Sprintf("Failed to pull image %[1]q: failed to pull and "+
		"unpack image %[1]q: failed to resolve reference %[1]q: failed "+
		"to do request: Head \"https://%s/v2/team/manifests/1\": dial "+
		"tcp: lookup %s on 10.96.0.10:53: no such host", image,
		unreachableRegistry, unreachableRegistry)
	return err, fmt.Sprintf("Back-off pulling image %q", image)
}

func TestExplainRegistryPullTextBlamesSharedRegistry(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 4, detailedPull)
	requireCause(t, f.explain(), first, "registry//"+unreachableRegistry)
}

// failingFor moves the clock so the back-off-only pulls (failing since
// two minutes after t0) have failed for age.
func failingFor(f *fixture, age time.Duration) {
	f.now = t0.Add(2*time.Minute + age)
}

func blamesRegistry(f *fixture, id inventory.EntityID) bool {
	c, ok := f.explain().CauseOf(id)
	return ok && c.Root.Kind == kube.KindRegistry
}

// A pull that says only "back-off" names no cause: a missing tag looks
// the same until the kubelet's NotFound arrives, so a young failure
// blames no registry that serves other pods, however many pulls fail.
func TestExplainRegistryPullTextSparesFreshBackoffOnly(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 4, backoffOnly)
	healthyPull(f, t0)
	failingFor(f, PullReasonWait-time.Second)
	if blamesRegistry(f, first) {
		t.Fatal("fresh back-off only blamed the registry")
	}
}

// A registry nothing ever started from has no pull to tell its images'
// trouble from its own, and a name that does not resolve leaves only the
// back-off: several silent images blame it at once, so no page names a
// workload first.
func TestExplainRegistryPullTextBlamesFreshBackoffOfUnservedRegistry(
	t *testing.T,
) {
	f := newFixture(t)
	first := registryPullFixture(f, 4, backoffOnly)
	failingFor(f, time.Second)
	requireCause(t, f.explain(), first, "registry//"+unreachableRegistry)
}

// Past the wait the kubelet would have named the error: a pull still
// silent, with no image-level error anywhere at the registry, is the
// registry's.
func TestExplainRegistryPullTextBlamesLongBackoffOnly(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 4, backoffOnly)
	failingFor(f, PullReasonWait)
	requireCause(t, f.explain(), first, "registry//"+unreachableRegistry)
}

// One pull of the registry reporting a missing image keeps the silent
// ones unblamed however long they fail: they may be the same mistake.
func TestExplainRegistryPullTextSparesBackoffBesideNotFound(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 4, func(image string) (string, string) {
		if strings.HasSuffix(image, "service-3:1") {
			return fmt.Sprintf("Failed to pull image %[1]q: rpc error: "+
					"code = NotFound desc = %[1]q: not found", image),
				fmt.Sprintf("Back-off pulling image %q", image)
		}
		return backoffOnly(image)
	})
	failingFor(f, 4*PullReasonWait)
	if blamesRegistry(f, first) {
		t.Fatal("silent pulls blamed beside a NotFound")
	}
}

func TestExplainRegistryPullTextSparesSingleImage(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 1, backoffOnly)
	failingFor(f, 4*PullReasonWait)
	if c, ok := f.explain().CauseOf(first); ok &&
		c.Root.Kind == kube.KindRegistry {
		t.Fatalf("one failing image blamed registry %v", c.Root)
	}
}

// A mount that timed out is no network fault of the registry, and an
// image with pull policy Never was never pulled: neither blames it.
func TestExplainRegistryPullTextIgnoresOtherEvents(t *testing.T) {
	cases := map[string]string{
		"pull policy never": "ImagePull.NeverPull",
		"plain pull":        "ImagePull",
	}
	for name, mode := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			var first inventory.EntityID
			for i := 0; i < 4; i++ {
				svc := fmt.Sprintf("service-%d", i)
				image := unreachableRegistry + "/team/" + svc + ":1"
				pod := f.workload("shop", svc, 1)[0]
				f.relate(containerOf(pod), inventory.Pulls,
					inventory.CoreID(kube.KindImage, "", image))
				f.apply(inventory.Observation{Kind: inventory.Noted,
					Entity: pod, Note: inventory.Note{
						At: t0.Add(time.Minute), Source: "kubelet",
						Reason: "FailedMount", Warning: true,
						Message: "Unable to attach or mount volumes: " +
							"timed out waiting for the condition"}})
				f.fail(containerOf(pod), detection.Mode(mode), failingH, 2,
					fmt.Sprintf("Container image %q is not present "+
						"with pull policy of Never", image))
				if first.IsZero() {
					first = containerOf(pod)
				}
			}
			if c, ok := f.explain().CauseOf(first); ok &&
				c.Root.Kind == kube.KindRegistry &&
				c.Mode == pullNetwork {
				t.Fatalf("mount timeout blamed registry %v", c.Root)
			}
		})
	}
}
