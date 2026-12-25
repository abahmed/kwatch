package detectors

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Grace periods of the well-known cluster kinds.
const (
	// DefaultCertificateIssue is how long an approved CSR may wait for
	// its signer; kube-controller-manager signs within seconds.
	DefaultCertificateIssue = 3 * time.Minute
	// DefaultServingApproval is how long a kubelet serving CSR may wait
	// for approval. kube-controller-manager never approves them, so an
	// approver must; until then the kubelet has no serving certificate
	// and logs, exec and metrics scraping fail on that node.
	DefaultServingApproval = 15 * time.Minute
	// DefaultClaimUnallocated is how long a pending pod's ResourceClaim
	// may stay unallocated before no device is likely to fit.
	DefaultClaimUnallocated = 5 * time.Minute
)

const kubeletServingSigner = "kubernetes.io/kubelet-serving"

// routeKinds are the Gateway API routes, which send traffic to Services.
var routeKinds = map[inventory.Kind]bool{
	"httproute": true, "grpcroute": true, "tlsroute": true,
	"tcproute": true, "udproute": true,
}

// kindFindings reports failures specific to well-known cluster kinds
// that the shared condition lists cannot name.
func kindFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if routeKinds[e.ID.Kind] ||
		kube.IsToolRoute(e.ID.Group, e.ID.Kind) {
		return routeBackends(ctx, e)
	}
	if e.ID.Kind == kindCRD {
		return append(conditionFindings(ctx, e),
			conversionBackendFindings(ctx, e)...)
	}
	var f detection.Finding
	var ok bool
	switch e.ID.Kind {
	case "certificatesigningrequest":
		f, ok = certificateRequest(ctx, e)
	case "resourceclaim":
		f, ok = claimUnallocated(ctx, e)
	}
	if !ok {
		return nil
	}
	return []detection.Finding{f}
}

// certificateRequest reports a denied CSR, and one that has no
// certificate although it was approved (no signer for its signerName),
// or, for the kubelet serving signer, has waited too long for approval.
func certificateRequest(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	signer := text(e, kube.AttrSignerName)
	evidence := []detection.Evidence{{Label: "signer", Value: signer}}
	if status, reason, since := condition(e, "Denied"); status == "True" {
		return detection.Finding{
			Reason: reasons.CertificateDenied, Severity: detection.Warning,
			Health: detection.Failing, Since: since,
			Summary:  "Certificate request was denied (" + reason + ")",
			Evidence: evidence,
		}, true
	}
	issued := flag(e, kube.AttrCertificateIssued)
	failed, _, _ := condition(e, "Failed")
	if issued || failed == "True" {
		return detection.Finding{}, false
	}
	approved, _, approvedAt := condition(e, "Approved")
	grace := DefaultCertificateIssue
	severity := detection.Warning
	since := approvedAt
	summary := "Certificate request was approved but no certificate " +
		"was issued; no signer handles " + signer
	if approved != "True" {
		if signer != kubeletServingSigner {
			return detection.Finding{}, false
		}
		if olderRequestWaits(ctx, e) {
			ctx.RecheckAfter(DefaultServingApproval)
			return detection.Finding{}, false
		}
		// A renewal waits while the old certificate still works, so it
		// is a digest line.
		severity = detection.Info
		grace, since = DefaultServingApproval, clusterSince(e,
			valueSince(e, kube.AttrCertificateIssued))
		summary = "Kubelet serving certificate request is waiting for " +
			"approval; kube-controller-manager never approves it"
		if node := text(e, kube.AttrRequestingNode); node != "" {
			evidence = append(evidence,
				detection.Evidence{Label: "node", Value: node})
		}
	}
	if !sustained(ctx, "certificate-not-issued", since, grace) {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason: reasons.CertificateNotIssued, Severity: severity,
		Health: detection.Failing, Since: since, Summary: summary,
		Evidence: evidence,
	}, true
}

// olderRequestWaits reports an earlier kubelet serving request of the same
// node that also waits for approval. A kubelet sends a new request while
// the last one goes unanswered; they are one problem, told by the oldest.
func olderRequestWaits(ctx detection.Context, e inventory.Entity) bool {
	node := text(e, kube.AttrRequestingNode)
	if ctx.Model == nil || node == "" {
		return false
	}
	created := timestamp(e, kube.AttrCreated)
	for _, id := range ctx.Model.Entities(e.ID.Kind) {
		other, ok := ctx.Model.Entity(id)
		if !ok || id == e.ID || !servingRequestWaits(other) ||
			text(other, kube.AttrRequestingNode) != node {
			continue
		}
		at := timestamp(other, kube.AttrCreated)
		if at.Before(created) ||
			at.Equal(created) && id.Name < e.ID.Name {
			return true
		}
	}
	return false
}

// servingRequestWaits reports a kubelet serving request nobody answered.
func servingRequestWaits(e inventory.Entity) bool {
	if text(e, kube.AttrSignerName) != kubeletServingSigner ||
		flag(e, kube.AttrCertificateIssued) {
		return false
	}
	for _, answer := range []string{"Approved", "Denied", "Failed"} {
		if status, _, _ := condition(e, answer); status == "True" {
			return false
		}
	}
	return true
}

// clusterSince is when the object was created by the cluster's own
// record, so a wait that began before kwatch looked is not restarted by
// it. An object without one counts from the fallback, kwatch's first
// sight of the state.
func clusterSince(e inventory.Entity, fallback time.Time) time.Time {
	if created := timestamp(e, kube.AttrCreated); !created.IsZero() {
		return created
	}
	return fallback
}

// claimUnallocated reports a ResourceClaim without an allocation whose
// owning pod is still pending: the scheduler found no device for it.
// Standalone claims are allocated only when a pod first uses them, so
// they are not judged.
func claimUnallocated(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	if ctx.Model == nil || flag(e, kube.AttrAllocated) {
		return detection.Finding{}, false
	}
	if _, known := e.Attribute(kube.AttrAllocated); !known {
		return detection.Finding{}, false
	}
	var waiting []string
	for _, id := range ctx.Model.Related(
		e.ID, inventory.OwnedBy, inventory.Outgoing,
	) {
		pod, ok := ctx.Model.Entity(id)
		if ok && id.Kind == kube.KindPod &&
			text(pod, kube.AttrPhase) == "Pending" {
			waiting = append(waiting, id.Name)
		}
	}
	since := clusterSince(e, valueSince(e, kube.AttrAllocated))
	if len(waiting) == 0 || !sustained(ctx, "claim-unallocated", since,
		DefaultClaimUnallocated) {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason: reasons.ResourceClaimUnallocated, Severity: detection.Warning,
		Health: detection.Failing, Since: since,
		Summary: "No device has been allocated for " +
			format.Duration(ctx.Now.Sub(since)) + "; pod " +
			strings.Join(waiting, ", ") + " cannot start",
		Evidence: []detection.Evidence{
			{Label: "waiting pod", Value: strings.Join(waiting, ", ")},
		},
	}, true
}

// listenerEvidence lists each failing listener a Gateway or ListenerSet
// reports, one evidence line per listener.
func listenerEvidence(e inventory.Entity) []detection.Evidence {
	problems := text(e, kube.AttrListenerProblems)
	if problems == "" {
		return nil
	}
	var out []detection.Evidence
	for _, problem := range strings.Split(problems, "; ") {
		out = append(out, detection.Evidence{Label: "listener", Value: problem})
	}
	return out
}
