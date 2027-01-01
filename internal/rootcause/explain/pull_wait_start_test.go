package explain

import (
	"fmt"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// sharedImagePulls builds n workloads that pull one image and fail
// with the back-off only; it returns the first container.
func sharedImagePulls(f *fixture, n int) inventory.EntityID {
	image := inventory.CoreID(kube.KindImage, "",
		unreachableRegistry+"/team/app:1")
	var first inventory.EntityID
	for i := range n {
		pod := f.workload("shop", fmt.Sprintf("app-%d", i), 1)[0]
		f.relate(containerOf(pod), inventory.Pulls, image)
		_, message := backoffOnly(image.Name)
		f.note(pod, "Error: ImagePullBackOff")
		f.fail(containerOf(pod), "ImagePull", failingH, 2, message)
		if first.IsZero() {
			first = containerOf(pod)
		}
	}
	return first
}

// healthyPull adds a pod that started a container from an image of the
// registry at the given time.
func healthyPull(f *fixture, startedAt time.Time) {
	pod := f.workload("shop", "healthy", 1)[0]
	image := inventory.CoreID(kube.KindImage, "",
		unreachableRegistry+"/team/ok:1")
	f.add(image)
	f.relate(containerOf(pod), inventory.Pulls, image)
	f.setAttrs(containerOf(pod), attrs{
		kube.AttrStartedAt: inventory.Time(startedAt)})
}

// One image failing in silence is no registry fault, however many pods
// run it and however long it fails: the reason is not visible.
func TestPullSilenceOfOneImageSparesItsRegistry(t *testing.T) {
	f := newFixture(t)
	first := sharedImagePulls(f, 3)
	failingFor(f, 4*PullReasonWait)
	if blamesRegistry(f, first) {
		t.Error("one silent image blamed its registry")
	}
}

// Several images silent together at a registry that started nothing
// since are its outage.
func TestPullSilenceOfSeveralImagesBlamesRegistry(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, MinSilentImages, backoffOnly)
	failingFor(f, 4*PullReasonWait)
	if !blamesRegistry(f, first) {
		t.Error("silent pulls of several images did not blame " +
			"their registry")
	}
}

// A registry whose other pulls succeed after the failing ones began is
// serving: silence from images beside healthy pulls is not its fault.
func TestPullSilenceBesideHealthyPullsIsNotARegistryFault(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 3, backoffOnly)
	healthyPull(f, t0.Add(5*time.Minute))
	failingFor(f, 4*PullReasonWait)
	if blamesRegistry(f, first) {
		t.Error("silent pulls blamed a registry that is serving others")
	}
}

// A start from before the failing pull began says nothing about the
// registry now: the blame stands.
func TestPullSilenceKeepsBlameWhenHealthyPullsAreOlder(t *testing.T) {
	f := newFixture(t)
	first := registryPullFixture(f, 3, backoffOnly)
	healthyPull(f, t0.Add(time.Minute))
	failingFor(f, 4*PullReasonWait)
	if !blamesRegistry(f, first) {
		t.Error("an older start spared a registry whose pulls fail")
	}
}

// A registry that refuses several repositories is cleared by a container
// that just started from another one, which needed a pull, and not by one
// that restarted in its pod from the image on its node.
func TestARestartFromTheNodeDoesNotClearARefusingRegistry(t *testing.T) {
	refused := func(image string) (string, string) {
		message := "failed to pull image \"" + image + "\": unexpected " +
			"status from HEAD request: 401 Unauthorized"
		return message, message
	}
	for name, c := range map[string]struct {
		restarts float64
		blamed   bool
	}{"first start": {0, false}, "restart": {3, true}} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			first := registryPullFixture(f, 3, refused)
			healthyPull(f, t0.Add(5*time.Minute))
			healthy := containerOf(f.workload("shop", "healthy", 1)[0])
			f.setAttrs(healthy, attrs{
				kube.AttrStartedAt: inventory.Time(t0.Add(5 * time.Minute)),
				kube.AttrRestarts:  inventory.Number(c.restarts)})
			failingFor(f, 4*PullReasonWait)
			if got := blamesRegistry(f, first); got != c.blamed {
				t.Errorf("registry blamed = %v, want %v", got, c.blamed)
			}
		})
	}
}
