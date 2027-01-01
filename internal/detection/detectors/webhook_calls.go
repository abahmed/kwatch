package detectors

import (
	"fmt"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Limits for one admission webhook's calls, read from the API server's
// metrics of them.
const (
	// slowHookMS: every create the webhook intercepts waits this long.
	slowHookMS = 2000.0
	// extremeHookMS is close to the API server's default 10s timeout,
	// where calls start to fail.
	extremeHookMS = 5000.0
	// failedHookPercent is the share of calls that fail.
	failedHookPercent = 20.0
	hookSlowSustain   = 5 * time.Minute
	// hookFailSustain is shorter: a webhook that fails closed refuses
	// requests while it fails.
	hookFailSustain = time.Minute
)

// WebhookCalls detects an admission webhook that is slow or that fails
// many calls, from how the API server's calls to it went. Webhook
// detects one that cannot be reached at all.
type WebhookCalls struct{}

// Name implements detection.Detector.
func (WebhookCalls) Name() string { return "webhook-calls" }

// Kinds implements detection.Detector.
func (WebhookCalls) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindMutatingWebhook, kube.KindValidatingHook}
}

// Detect implements detection.Detector.
func (WebhookCalls) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	var out []detection.Finding
	out = append(out, slowWebhookFinding(ctx, e)...)
	return append(out, failingWebhook(ctx, e)...)
}

// slowWebhookFinding reports a webhook whose calls take seconds. It is
// information unless the calls are close to the API server's timeout.
func slowWebhookFinding(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	p99, ok := number(e, kube.AttrWebhookP99)
	if !ok || !held(ctx, "webhook-slow", p99, slowHookMS) {
		return nil
	}
	severity, wait := detection.Info, hookSlowSustain
	if p99 >= extremeHookMS {
		severity, wait = detection.Warning, extremeSustain
	}
	since := ctx.Onset("webhook-slow", ctx.Now)
	if !sustained(ctx, "webhook-slow", since, wait) {
		return nil
	}
	hook := text(e, kube.AttrWebhookSlowest)
	return []detection.Finding{{
		Reason: reasons.WebhookSlow, Severity: severity, Since: since,
		Summary: "Admission webhook " + hook + " takes " +
			millisText(p99) + " per call (p99); every request it " +
			"intercepts waits for it",
		Evidence: webhookEvidence(e),
	}}
}

// failingWebhook reports a webhook that fails a large share of its own
// calls. One that fails closed refuses those requests; one set to ignore
// failures lets them through unchecked.
func failingWebhook(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	share, ok := number(e, kube.AttrWebhookClosedShare)
	if !ok || !held(ctx, "webhook-closed", share, failedHookPercent) {
		return failingOpen(ctx, e)
	}
	since := ctx.Onset("webhook-closed", ctx.Now)
	if !sustained(ctx, "webhook-closed", since, hookFailSustain) {
		return nil
	}
	hook := failingHook(e, kube.AttrWebhookClosedHook)
	return []detection.Finding{{
		Reason: reasons.WebhookRejecting, Severity: detection.Warning,
		Since: since,
		Summary: fmt.Sprintf("Admission webhook %s fails %s of "+
			"its calls and fails closed: those requests are "+
			"refused", hook, percentText(share)),
		Evidence: failureEvidence(e, hook),
	}}
}

func failingOpen(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	share, ok := number(e, kube.AttrWebhookOpenShare)
	if !ok || !held(ctx, "webhook-open", share, failedHookPercent) {
		return nil
	}
	since := ctx.Onset("webhook-open", ctx.Now)
	if !sustained(ctx, "webhook-open", since, hookSlowSustain) {
		return nil
	}
	hook := failingHook(e, kube.AttrWebhookOpenHook)
	return []detection.Finding{{
		Reason: reasons.WebhookFailingOpen, Severity: detection.Info,
		Since: since,
		Summary: fmt.Sprintf("Admission webhook %s fails %s of its "+
			"calls; it is set to ignore failures, so its checks are "+
			"skipped", hook, percentText(share)),
		Evidence: failureEvidence(e, hook),
	}}
}

// failingHook names the webhook whose own share of failed calls the
// finding reports, from the attribute key. Numbers that do not name it
// name the configuration: the slowest webhook may be a healthy one.
func failingHook(e inventory.Entity, key string) string {
	if hook := text(e, key); hook != "" {
		return hook
	}
	return e.ID.Name
}

// failureEvidence is webhookEvidence without the latency when that is
// another webhook's: the slowest one is not always the failing one.
func failureEvidence(
	e inventory.Entity, hook string,
) []detection.Evidence {
	out := webhookEvidence(e)
	if text(e, kube.AttrWebhookSlowest) == hook {
		return out
	}
	kept := out[:0]
	for _, ev := range out {
		if ev.Label != p99Label {
			kept = append(kept, ev)
		}
	}
	return kept
}

// p99Label labels the slowest webhook's latency.
const p99Label = "p99 per call"

// webhookEvidence is what the API server measured of the calls.
func webhookEvidence(e inventory.Entity) []detection.Evidence {
	var out []detection.Evidence
	if p99, ok := number(e, kube.AttrWebhookP99); ok {
		out = append(out, detection.Evidence{
			Label: p99Label, Value: millisText(p99)})
	}
	if calls, ok := number(e, kube.AttrWebhookCalls); ok {
		out = append(out, detection.Evidence{Label: "calls measured",
			Value: fmt.Sprintf("%.0f", calls)})
	}
	if policy := strings.TrimSpace(
		text(e, kube.AttrFailurePolicy)); policy != "" {
		out = append(out, detection.Evidence{
			Label: "failure policy", Value: policy})
	}
	return out
}
