package detectors

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultBudgetBlocked is how long a PDB may block every disruption before
// it matters: drains and upgrades wait on it.
const DefaultBudgetBlocked = 10 * time.Minute

// DefaultBudgetTooStrict is how long a budget that can never allow an
// eviction may block a drain. Every pod it expects is healthy and still
// none may go, so minAvailable equals the replica count: no replacement
// is on its way and waiting cannot help. The minute only absorbs the lag
// of the budget's status after the cordon.
const DefaultBudgetTooStrict = time.Minute

// Budget detects PodDisruptionBudgets that block all disruptions because
// the pods they protect are unhealthy.
type Budget struct{}

// Name implements detection.Detector.
func (Budget) Name() string { return "disruption-budget" }

// Kinds implements detection.Detector.
func (Budget) Kinds() []inventory.Kind { return []inventory.Kind{kube.KindPDB} }

// Detect implements detection.Detector.
func (Budget) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	out := budgetMisconfiguration(ctx, e)
	if f, ok := budgetBlocking(ctx, e); ok {
		out = append(out, f)
	}
	if f, ok := budgetBlocksDrain(ctx, e); ok {
		out = append(out, f)
	}
	return out
}

func budgetBlocking(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	allowed, _ := number(e, kube.AttrDisruptionsAllowed)
	healthy, _ := number(e, kube.AttrCurrentHealthy)
	desired, _ := number(e, kube.AttrDesiredHealthy)
	expected, _ := number(e, kube.AttrExpectedPods)
	if allowed > 0 || expected == 0 || healthy >= desired {
		return detection.Finding{}, false
	}
	since := valueSince(e, kube.AttrDisruptionsAllowed)
	if !sustained(ctx, "pdb-blocked", since, DefaultBudgetBlocked) {
		return detection.Finding{}, false
	}
	return detection.Finding{
		Reason: reasons.PdbViolation, Severity: detection.Warning,
		Since: since,
		Summary: "Disruption budget blocks node drains: too few healthy " +
			"pods",
	}, true
}

// Quota detects ResourceQuotas with an exhausted resource, or resources
// close to their hard limit.
type Quota struct{}

// Name implements detection.Detector.
func (Quota) Name() string { return "quota" }

// Kinds implements detection.Detector.
func (Quota) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindQuota}
}

// Detect implements detection.Detector.
func (Quota) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	exhausted := withoutZeroHard(
		text(e, kube.AttrExhausted), text(e, kube.AttrQuotaZeroHard))
	if exhausted == "" {
		if f, ok := quotaForbidsCreates(ctx, e); ok {
			return []detection.Finding{f}
		}
		return nil
	}
	// Used equal to hard is a full quota, not yet a failure: it is a
	// warning only once a controller was refused for exceeding it.
	severity := detection.Info
	if quotaRefusedCreate(ctx, e.ID.Namespace, "") {
		severity = detection.Warning
	}
	if service, caller, ok := serviceLeftOut(ctx, e, exhausted); ok {
		return []detection.Finding{{
			Reason:   reasons.ResourceQuotaExhausted,
			Severity: detection.Warning,
			Since:    valueSince(e, kube.AttrExhausted),
			Summary: "Namespace quota has no room for Service " +
				service.Name + ", which " + caller.Name + " calls",
			Evidence: []detection.Evidence{
				{Label: detection.EvidenceMissingService,
					Value: service.Name + "." + service.Namespace},
			},
		}}
	}
	return []detection.Finding{{
		Reason:   reasons.ResourceQuotaExhausted,
		Severity: severity,
		Since:    valueSince(e, kube.AttrExhausted),
		Summary: "Namespace quota is used up (" +
			strings.ReplaceAll(exhausted, ",", ", ") + ")",
	}}
}

// quotaForbidsCreates reports a quota whose zero limit just refused a
// create. A zero limit alone is deliberate and says nothing, but once a
// controller is refused by this very quota it is why the pods are missing.
func quotaForbidsCreates(
	ctx detection.Context, e inventory.Entity,
) (detection.Finding, bool) {
	zero := text(e, kube.AttrQuotaZeroHard)
	if !quotaRefusedCreate(ctx, e.ID.Namespace, e.ID.Name) {
		return detection.Finding{}, false
	}
	if zero == "" {
		// A scope or a missing request refused it, not a used-up limit.
		return detection.Finding{
			Reason:   reasons.ResourceQuotaExhausted,
			Severity: detection.Warning,
			Since:    ctx.Now,
			Summary:  "Namespace quota refuses the creates that name it",
		}, true
	}
	return detection.Finding{
		Reason:   reasons.ResourceQuotaExhausted,
		Severity: detection.Warning,
		Since:    valueSince(e, kube.AttrQuotaZeroHard),
		Summary: "Namespace quota allows none of: " +
			strings.ReplaceAll(zero, ",", ", "),
	}, true
}

// withoutZeroHard drops the resources whose hard limit is zero from the
// exhausted list. A zero limit means "none allowed", not "ran out".
func withoutZeroHard(exhausted, zeroHard string) string {
	if zeroHard == "" {
		return exhausted
	}
	skip := strings.Split(zeroHard, ",")
	var kept []string
	for _, name := range strings.Split(exhausted, ",") {
		if name != "" && !slices.Contains(skip, name) {
			kept = append(kept, name)
		}
	}
	return strings.Join(kept, ",")
}

// Attachment detects CSI volume attachments that failed to attach or
// cannot detach.
type Attachment struct{}

// Name implements detection.Detector.
func (Attachment) Name() string { return "volume-attachment" }

// Kinds implements detection.Detector.
func (Attachment) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindVolumeAttachment}
}

// Detect implements detection.Detector.
func (Attachment) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	out := detachFailure(ctx, e)
	message := text(e, kube.AttrAttachError)
	since := valueSince(e, kube.AttrAttachError)
	// Any failed attempt sets the error, and a successful retry clears
	// it, so only an error that lasts is a problem.
	if message == "" ||
		!sustained(ctx, "attach-error", since, DefaultCustomFailing) {
		return out
	}
	return append(out, detection.Finding{
		Reason:   reasons.VolumeAttachmentFailure,
		Severity: detection.Critical,
		Since:    since,
		Summary:  "Volume cannot be attached to its node",
		Evidence: []detection.Evidence{{Label: "error", Value: message}},
	})
}

// Webhook detects admission webhooks whose backend Service is missing or
// has no ready endpoints. With failurePolicy Fail this blocks every create
// or update the webhook intercepts.
type Webhook struct{}

// Name implements detection.Detector.
func (Webhook) Name() string { return "webhook" }

// Kinds implements detection.Detector.
func (Webhook) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindMutatingWebhook, kube.KindValidatingHook}
}

// Detect implements detection.Detector. Each Service is judged by the
// failure policy of the webhooks that call it: one that only an Ignore
// webhook calls is skipped by requests, whatever the other webhooks of
// the configuration are set to.
func (Webhook) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if ctx.Model == nil {
		return nil
	}
	closed := closedBackends(e)
	rejected := len(closed) > 0 && webhookRejected(ctx, e)
	var out []detection.Finding
	for _, service := range ctx.Model.Related(
		e.ID, inventory.Serves, inventory.Outgoing,
	) {
		if !ctx.Synced(kube.KindService) {
			return nil
		}
		b := backend{config: e.ID, service: service,
			blocking: closed[service.Namespace+"/"+service.Name]}
		b.rejected = b.blocking && rejected
		if f, ok := backendFinding(ctx, e, b); ok {
			out = append(out, f)
		}
	}
	return out
}

// closedBackends are the Services, as "namespace/name", that a webhook
// failing closed calls.
func closedBackends(e inventory.Entity) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Split(
		text(e, kube.AttrWebhookClosedServices), ",") {
		if name != "" {
			out[name] = true
		}
	}
	return out
}

// backendFinding is the finding for a Service whose webhook cannot call
// it: the Service does not exist, or nothing behind it is ready. The
// rules' reach is judged only once the backend is known to be dead:
// judging it can consult kinds kwatch never syncs, and an evaluation
// that missed a kind keeps the detector's earlier findings instead of
// clearing them (Evaluation.Keeping), so asking on a healthy backend
// would hold a cleared finding forever.
func backendFinding(
	ctx detection.Context, config inventory.Entity, b backend,
) (detection.Finding, bool) {
	if !ctx.Model.Exists(b.service) {
		b.reach = closedReach(ctx, config, b)
		return b.leftover(ctx, b.finding(reasons.WebhookBackendNotFound,
			"Admission webhook calls Service "+b.service.Name+
				", which does not exist", "is gone")), true
	}
	ready, known := readyEndpoints(ctx, b.service)
	if !known || ready > 0 || backendsAreStarting(ctx, b.service) {
		return detection.Finding{}, false
	}
	b.reach = closedReach(ctx, config, b)
	return b.leftover(ctx, b.finding(reasons.WebhookNoEndpoints,
		"Admission webhook backend "+b.service.Name+" has no ready pods",
		"has no ready pods")), true
}

// closedReach is what the fail-closed webhooks' rules intercept among
// the objects that exist now; nothing for a backend that only Ignore
// webhooks call, whose reach never matters.
func closedReach(
	ctx detection.Context, config inventory.Entity, b backend,
) kube.WebhookReach {
	if !b.blocking {
		return kube.WebhookReach{}
	}
	return kube.ClosedRuleReach(ctx.Model, ctx.Synced, config, b.service)
}

// leftover dates the finding of a dead backend from the cluster's
// record (backendDownSince) and marks it, when it blocks nothing, a
// leftover of its namespace's absent backend; see leftoverOf.
func (b backend) leftover(
	ctx detection.Context, f detection.Finding,
) detection.Finding {
	f.Since = backendDownSince(ctx, b.service)
	if f.Severity > detection.Info {
		return f
	}
	return asLeftover(ctx, f, b.config, b.service.Namespace)
}

// readyEndpoints sums ready endpoints across a Service's slices.
func readyEndpoints(
	ctx detection.Context, service inventory.EntityID,
) (float64, bool) {
	if !ctx.Synced(kube.KindEndpointSlice) {
		return 0, false
	}
	slices := ctx.Model.Related(service, inventory.Backs, inventory.Incoming)
	if len(slices) == 0 {
		return 0, noSlicesMeansNone(ctx, service)
	}
	ready := 0.0
	for _, id := range slices {
		if slice, ok := ctx.Model.Entity(id); ok {
			up, _ := number(slice, kube.AttrEndpointsReady)
			ready += up
		}
	}
	return ready, true
}

// DefaultNoSlices is how long a Service may have no EndpointSlices at all
// before that counts as nothing ready: the controller creates a new
// Service's slices within seconds, so a longer absence (slices deleted,
// or a selectorless Service nobody backs) leaves the webhook uncallable.
const DefaultNoSlices = time.Minute

// noSlicesMeansNone reports whether a synced kind holding no slice of
// the Service is itself the answer "zero ready endpoints". An
// ExternalName Service never has slices, and a new one has none yet.
func noSlicesMeansNone(
	ctx detection.Context, service inventory.EntityID,
) bool {
	e, ok := ctx.Model.Entity(service)
	if !ok {
		return false
	}
	if _, external := e.Attribute(kube.AttrExternalName); external {
		return false
	}
	return sustained(ctx, "webhook-no-slices/"+service.String(),
		time.Time{}, DefaultNoSlices)
}
