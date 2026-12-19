package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// MinSilentImages is how many distinct images must fail in silence at
// one registry before kwatch blames it for them. One image failing
// with only the back-off may be a missing tag whose NotFound the
// kubelet never reported or kwatch never saw (a first install, a lost
// state, an expired event); several failing at once at one registry
// that serves nothing else are one registry refusing them all.
const MinSilentImages = 2

// silenceBlamesRegistry reports whether the silent pulls of effect
// (they already outlasted PullReasonWait with no image-level error at
// the host) are the registry's: at least MinSilentImages images fail in
// silence there, and no container started from an image at that host
// since the pull began, which a refusing registry would not allow.
func (v *view) silenceBlamesRegistry(
	effect inventory.EntityID, host string,
) bool {
	return v.silentImagesAt(host) >= MinSilentImages &&
		!v.pulledSince(host, v.pullFailingSince(effect))
}

// silentImagesAt counts the distinct images pulled from the registry
// host whose pulls fail with no cause text.
func (v *view) silentImagesAt(host string) int {
	if n, ok := v.silentImages[host]; ok {
		return n
	}
	images := map[inventory.EntityID]bool{}
	for id := range v.s.Findings {
		text, ok := v.pullText(id)
		if !ok || classifyRegistryPull(text) != pullUnexplained ||
			v.pullHost(id) != host {
			continue
		}
		for _, image := range v.pullImages(id) {
			images[image] = true
		}
	}
	if v.silentImages == nil {
		v.silentImages = map[string]int{}
	}
	v.silentImages[host] = len(images)
	return len(images)
}

// pulledSince reports whether a container started from an image at the
// registry host after since: the registry is serving pulls, so a pull
// that fails in silence is that image's own trouble.
func (v *view) pulledSince(host string, since time.Time) bool {
	for _, image := range v.s.Model.Entities(kube.KindImage) {
		if registryOf(image).Name != host {
			continue
		}
		for _, user := range v.s.Model.Related(
			image, inventory.Pulls, inventory.Incoming) {
			if v.startedAfter(user, since) {
				return true
			}
		}
	}
	return false
}

// startedAfter reports a container, or a pod, that started after since
// and is not failing to pull.
func (v *view) startedAfter(id inventory.EntityID, since time.Time) bool {
	e, ok := v.s.Model.Entity(id)
	if !ok || v.hasMode(id, []detection.Mode{detection.ModeImagePull}) {
		return false
	}
	for _, name := range []string{kube.AttrStartedAt,
		kube.AttrContainersStarted} {
		if t, ok := attrTime(e, name); ok && t.After(since) {
			return true
		}
	}
	return false
}
