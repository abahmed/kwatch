package dashboard

import (
	"fmt"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// provenCause is the cause a detector proved from what a member
// reported, said before any timing: an image not built for its node's
// CPU, as the "exec format error" on a node of a known architecture
// shows, else an image tag the cause's own pods cannot pull because
// the registry answers that it has none. "" when no member proves one.
// The first member by name is used, so the sentence is stable.
func provenCause(p incident.Incident) string {
	if arch := archCause(p); arch != "" {
		return arch
	}
	return missingImageCause(p)
}

// archCause is the image not built for its node's CPU, "" without one.
func archCause(p incident.Incident) string {
	best, found := detection.Finding{}, false
	for _, f := range p.Members {
		if f.Advisory || evidenceOf(f, detection.EvidenceArchNode) == "" {
			continue
		}
		if !found || f.Entity.String() < best.Entity.String() {
			best, found = f, true
		}
	}
	if !found {
		return ""
	}
	image := "Its image"
	if ref := evidenceOf(best, detection.EvidenceArchImage); ref != "" {
		image += " " + shortImage(ref)
	}
	return redact.Evidence(image + " is not built for the CPU of " +
		evidenceOf(best, detection.EvidenceArchNode) +
		", so it fails with \"exec format error\".")
}

// missingImageCause says that the cause's own pods cannot start because
// their registry answers "not found" for the image: "Image web:1.8.2 is
// not in its registry (registry.example.com answers “not found”), so
// deployment web can't start its pods." The objects it fails besides
// are counted after it. "" when no pod of the cause's own says so: a
// pull that fails for another reason, or the pull of another workload,
// proves nothing about this cause.
func missingImageCause(p incident.Incident) string {
	root := p.Root
	if p.Cause != nil && p.Cause.Root.Name != "" {
		root = p.Cause.Root
	}
	image, at := "", ""
	for _, f := range p.Members {
		ref := pulledMissing(f)
		if f.Advisory || ref == "" || !ownedName(p, root, f.Entity) {
			continue
		}
		if image == "" || f.Entity.String() < at {
			image, at = ref, f.Entity.String()
		}
	}
	if image == "" {
		return ""
	}
	text := "Image " + shortImage(image) + " is not in its registry (" +
		rootcause.RegistryHost(image) + " answers “not found”), so " +
		strings.ToLower(kindDisplay(root)) + " " + root.Name +
		" can't start"
	if root.Kind != kube.KindPod {
		text += " its pods"
	}
	text += "."
	if n := failingObjects(p); n > 1 && othersOutside(p, root) {
		text += fmt.Sprintf(" It is the common cause of %d failing "+
			"objects.", n)
	}
	return redact.Evidence(text)
}

// pulledMissing is the image a member's pull error says its registry
// does not have: the kubelet's Failed event, else its waiting note.
func pulledMissing(f detection.Finding) string {
	for _, label := range []string{detection.EvidencePullError,
		"message", detection.EvidenceError} {
		if image := rootcause.MissingImage(
			evidenceOf(f, label)); image != "" {
			return image
		}
	}
	return ""
}

// othersOutside reports a failing member that is not root's own.
func othersOutside(
	p incident.Incident, root inventory.EntityID,
) bool {
	for _, f := range p.Members {
		if !f.Advisory && !ownedName(p, root, f.Entity) {
			return true
		}
	}
	return false
}

// evidenceOf is the finding's first value for label, "" without one.
func evidenceOf(f detection.Finding, label string) string {
	for _, e := range f.Evidence {
		if e.Label == label {
			return strings.TrimSpace(e.Value)
		}
	}
	return ""
}
