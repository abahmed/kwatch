package explain

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// PullReasonWait is how long a pull may fail before a missing reason
// means the reason is not coming. The kubelet retries a failed pull
// with a back-off that doubles from 10 seconds up to a cap of 5
// minutes (its maximum container back-off), and every retry that
// reaches the runtime reports the runtime's own error, so a pull that
// has failed for a full cap with no such text has told us nothing: the
// event was deduplicated, expired or never kept. Before that, the
// first error, such as a missing tag, may simply not have arrived yet.
const PullReasonWait = 5 * time.Minute

// pullReasonKnown reports whether a pull that fails without a cause
// has failed long enough to blame its registry, as it does only when
// no pull of that registry reports an image-level error. Pulls that
// have waited less may still be missing tags the kubelet has not named
// yet. A silent pull blames it only when several images fail in silence
// there and none has started since (silenceBlamesRegistry).
func (v *view) pullReasonKnown(effect inventory.EntityID, host string) bool {
	since := v.pullFailingSince(effect)
	if since.IsZero() || v.s.Now.Sub(since) < PullReasonWait {
		return false
	}
	if v.imageErrorAt(host) {
		return false
	}
	return v.silenceBlamesRegistry(effect, host)
}

// pullFailingSince is when the pulls of effect began to fail: the
// earliest of its pull findings and of the pod's last readiness
// change, which the kubelet reports and which survives a kwatch that
// started late or lost the pod's events. Zero when unknown.
func (v *view) pullFailingSince(effect inventory.EntityID) time.Time {
	var since time.Time
	note := func(t time.Time) {
		if !t.IsZero() && (since.IsZero() || t.Before(since)) {
			since = t
		}
	}
	for _, f := range v.s.Findings[effect] {
		if f.Mode.Within(detection.ModeImagePull) {
			note(f.Since)
		}
	}
	if since.IsZero() {
		return since
	}
	if pod, ok := v.podOf(effect); ok {
		if e, found := v.s.Model.Entity(pod); found {
			if t, ok := attrTime(e, kube.AttrReadySince); ok {
				note(t)
			}
		}
	}
	return since
}

// imageErrorAt reports whether any pull from the registry host failed
// with an image-level error (a missing tag, an unknown manifest, an
// invalid reference): then the registry answers and the pulls that
// name no cause are as likely the same mistake.
func (v *view) imageErrorAt(host string) bool {
	if known, ok := v.imageErrors[host]; ok {
		return known
	}
	found := false
	for id := range v.s.Findings {
		text, ok := v.pullText(id)
		if !ok || !imageErrorPattern.MatchString(strings.ToLower(text)) ||
			v.pullHost(id) != host {
			continue
		}
		found = true
		break
	}
	if v.imageErrors == nil {
		v.imageErrors = map[string]bool{}
	}
	v.imageErrors[host] = found
	return found
}

// pullHost is the registry host id pulls from, read from its own image
// or, for a pod, from its containers'.
func (v *view) pullHost(id inventory.EntityID) string {
	for _, image := range v.pullImages(id) {
		return registryOf(image).Name
	}
	return ""
}

// pullImages are the images id pulls, read from itself or, for a pod,
// from its containers.
func (v *view) pullImages(id inventory.EntityID) []inventory.EntityID {
	sources := append([]inventory.EntityID{id},
		v.s.Model.Related(id, inventory.PartOf, inventory.Incoming)...)
	var images []inventory.EntityID
	for _, source := range sources {
		images = append(images, v.s.Model.Related(
			source, inventory.Pulls, inventory.Outgoing)...)
	}
	return images
}
