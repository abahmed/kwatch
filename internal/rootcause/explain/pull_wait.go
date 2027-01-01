package explain

import (
	"slices"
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
// yet, unless nothing ever started from the registry. A silent pull
// blames it only when several images fail in silence
// there and none has started since (silenceBlamesRegistry).
func (v *view) pullReasonKnown(effect inventory.EntityID, host string) bool {
	since := v.pullFailingSince(effect)
	if since.IsZero() || !v.s.verifiable(kube.KindEvent) {
		// The kubelet writes the reason of each failed pull in an
		// event; the back-off then replaces it in the container's
		// status. Events kwatch cannot read leave no silence to read.
		return false
	}
	// A registry no container ever started from has no pull that
	// succeeded to tell its images' trouble from its own, and the
	// kubelet's reason may never come (a name that does not resolve
	// leaves only the back-off): it needs no wait. One that serves
	// other pods waits for the reason a missing tag would give.
	if v.hostServed(host) {
		// Silence says something only to one who listened: a pull that
		// failed before kwatch did had its reason in an event that is
		// gone, and the registry has served others.
		if v.observedAtStart(since) || v.predatesStart(since) {
			return false
		}
		if v.s.Now.Sub(since) < PullReasonWait {
			v.decidesAt(since.Add(PullReasonWait))
			return false
		}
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
// or, for a pod, from its containers'. With several hosts the smallest
// name wins, so the same input always reads the same.
func (v *view) pullHost(id inventory.EntityID) string {
	host := ""
	for _, image := range v.pullImages(id) {
		if name := registryOf(image).Name; host == "" || name < host {
			host = name
		}
	}
	return host
}

// pullImages are the images id pulls, read from itself or, for a pod,
// from the containers that fail to pull: a container that pulled fine
// is no evidence about the registry. A pod whose containers carry no
// pull finding of their own falls back to all of them. Sorted.
func (v *view) pullImages(id inventory.EntityID) []inventory.EntityID {
	parts := v.s.Model.Related(id, inventory.PartOf, inventory.Incoming)
	var failing []inventory.EntityID
	for _, c := range parts {
		if v.hasMode(c, []detection.Mode{detection.ModeImagePull}) {
			failing = append(failing, c)
		}
	}
	if len(failing) == 0 {
		failing = parts
	}
	var images []inventory.EntityID
	for _, source := range append([]inventory.EntityID{id}, failing...) {
		images = append(images, v.s.Model.Related(
			source, inventory.Pulls, inventory.Outgoing)...)
	}
	slices.SortFunc(images, func(a, b inventory.EntityID) int {
		return strings.Compare(a.String(), b.String())
	})
	return slices.Compact(images)
}

// hostServed reports a container that started from an image at the
// registry host and is not failing to pull: the registry served it, at
// any time. It reads the containers, not the Image entities, which a
// source may never report.
func (v *view) hostServed(host string) bool {
	if served, ok := v.served[host]; ok {
		return served
	}
	found := false
	for _, c := range v.s.Model.Entities(kube.KindContainer) {
		if !v.startedAfter(c, time.Time{}) {
			continue
		}
		for _, image := range v.s.Model.Related(
			c, inventory.Pulls, inventory.Outgoing) {
			if registryOf(image).Name == host {
				found = true
			}
		}
	}
	if v.served == nil {
		v.served = map[string]bool{}
	}
	v.served[host] = found
	return found
}
