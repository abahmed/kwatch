package detectors

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// gatewayEditWindow is how long before requests began to fail an edit
// of the gateway's configuration may be and still stand beside them.
const gatewayEditWindow = 10 * time.Minute

// GatewayRequests detects a Service whose requests a gateway counts as
// failed (5xx or 404) when that says something: no pod is behind the
// Service, so someone still calls it, or the failures began right after
// the gateway's configuration was edited. Failures with neither stay
// quiet: they are only quoted as evidence elsewhere.
type GatewayRequests struct{}

// Name implements detection.Detector.
func (GatewayRequests) Name() string { return "gateway-requests" }

// Kinds implements detection.Detector.
func (GatewayRequests) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindService}
}

// Detect implements detection.Detector.
func (GatewayRequests) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	failed := gatewayFailed(e)
	if failed == 0 || ctx.Model == nil {
		return nil
	}
	since := timestamp(e, kube.AttrGatewayFailingSince)
	if !noPodBehind(ctx, e) && !editedBefore(ctx, e.ID, since) {
		return nil
	}
	count, _ := number(e, kube.AttrGatewayRequests)
	return []detection.Finding{{
		Reason: reasons.GatewayRequestsFailing,
		// Since stays zero until the gateway has seen the onset.
		Severity: detection.Warning, Since: since, Symptom: true,
		Summary: "requests to it fail at the gateway: " +
			itoa(failed) + " of " + itoa(count),
		Evidence: GatewayEvidence(e),
	}}
}

func gatewayFailed(e inventory.Entity) float64 {
	errs, _ := number(e, kube.AttrGatewayErrors)
	notFound, _ := number(e, kube.AttrGatewayNotFound)
	return errs + notFound
}

// GatewayEvidence quotes what gateways counted for a Service; nil when
// they counted no failure.
func GatewayEvidence(e inventory.Entity) []detection.Evidence {
	failed := gatewayFailed(e)
	if failed == 0 {
		return nil
	}
	count, _ := number(e, kube.AttrGatewayRequests)
	var kinds []string
	for _, k := range []struct{ name, attr string }{
		{"5xx", kube.AttrGatewayErrors},
		{"404", kube.AttrGatewayNotFound},
		{"of them 504", kube.AttrGatewayTimeouts},
	} {
		if v, _ := number(e, k.attr); v > 0 {
			kinds = append(kinds, k.name+" "+itoa(v))
		}
	}
	out := []detection.Evidence{
		{Label: detection.EvidenceGatewayCount,
			Value: itoa(failed) + " of " + itoa(count)},
		{Label: detection.EvidenceGatewayKinds,
			Value: strings.Join(kinds, ", ")},
	}
	if s, ok := number(e, kube.AttrGatewayLatency); ok && s > 0 {
		out = append(out, detection.Evidence{
			Label: detection.EvidenceGatewayLatency,
			Value: strconv.FormatFloat(s, 'f', 3, 64) + "s"})
	}
	return out
}

// noPodBehind reports a Service with a selector and no endpoint at all.
func noPodBehind(ctx detection.Context, e inventory.Entity) bool {
	if text(e, kube.AttrSelector) == "" ||
		!ctx.SyncedFor(kube.KindEndpointSlice,
			reasons.GatewayRequestsFailing) {
		return false
	}
	slices := ctx.Model.Related(e.ID, inventory.Backs, inventory.Incoming)
	if len(slices) == 0 {
		return false
	}
	endpoints, _, _ := sumEndpoints(ctx, slices)
	return endpoints == 0
}

// editedBefore reports an edit of the gateway's configuration shortly
// before the failures of service began. A creation is not an edit.
func editedBefore(
	ctx detection.Context, service inventory.EntityID, since time.Time,
) bool {
	if since.IsZero() {
		return false
	}
	for _, config := range kube.GatewayConfigs(ctx.Model, service) {
		for _, c := range ctx.Model.Changes(
			config, since.Add(-gatewayEditWindow)) {
			if !c.Created && !c.Deleted &&
				!c.At.After(since.Add(time.Minute)) {
				return true
			}
		}
	}
	return false
}
