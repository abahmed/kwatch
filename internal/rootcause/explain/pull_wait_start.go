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

// silentPulls is what the pulls failing in silence at one registry
// host show: how many distinct images they pull, and whether every one
// comes from a pod that names no image pull Secret.
type silentPulls struct {
	images    int
	anonymous bool
}

// silenceBlamesRegistry reports whether the silent pulls of effect
// (they already outlasted PullReasonWait with no image-level error at
// the host) are the registry's: at least MinSilentImages images fail in
// silence there, no login tells them apart from the pulls the registry
// serves, and no container started from an image at that host since
// the pull began, which a refusing registry would not allow.
func (v *view) silenceBlamesRegistry(
	effect inventory.EntityID, host string,
) bool {
	silent := v.silentAt(host)
	return silent.images >= MinSilentImages &&
		!v.loginTellsApart(host, silent) &&
		!v.pulledSince(host, v.pullFailingSince(effect))
}

// loginTellsApart reports silent pulls that all send no login, at a
// registry that healthy pods log in to. A registry that refuses
// anonymous pulls fails exactly those, and only its answer, which is
// not seen, tells that from a registry fault. kwatch says less: the
// silence blames no registry, and no login is blamed without the
// refusal (anonymousBesideLogins).
func (v *view) loginTellsApart(host string, silent silentPulls) bool {
	return silent.anonymous && len(v.loggedIn(host)) > 0
}

// silentAt reads the pulls from the registry host that fail with no
// cause text.
func (v *view) silentAt(host string) silentPulls {
	if s, ok := v.silent[host]; ok {
		return s
	}
	images := map[inventory.EntityID]bool{}
	anonymous := true
	for id := range v.s.Findings {
		if !v.silentPullAt(id, host) {
			continue
		}
		if pod, ok := v.podOf(id); !ok || v.namesPullSecret(pod) {
			anonymous = false
		}
		for _, image := range v.pullImages(id) {
			images[image] = true
		}
	}
	s := silentPulls{images: len(images),
		anonymous: anonymous && len(images) > 0}
	if v.silent == nil {
		v.silent = map[string]silentPulls{}
	}
	v.silent[host] = s
	return s
}

// silentPullAt reports a pull of id from the registry host that fails
// with no cause text.
func (v *view) silentPullAt(id inventory.EntityID, host string) bool {
	text, ok := v.pullText(id)
	return ok && classifyRegistryPull(text) == pullUnexplained &&
		v.pullHost(id) == host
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
