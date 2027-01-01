package kube

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// webhookMetricsSource writes the call statistics of admission webhooks
// onto the webhook configurations the informers observe. It only adds to
// them: a name the model does not know is not a configuration.
const webhookMetricsSource = "webhook-metrics"

// Attributes of a webhook configuration, from the API server's metrics
// of its calls since the previous round. The metrics name each webhook
// of a configuration: the latency is the slowest webhook's, and each
// failure share is the worst webhook's own share of its calls.
const (
	// AttrWebhookP99 is the 99th percentile of one call of the slowest
	// webhook, in milliseconds, and AttrWebhookCalls the calls of all
	// the configuration's webhooks.
	AttrWebhookP99   = "webhook.p99.ms"
	AttrWebhookCalls = "webhook.calls"
	// AttrWebhookSlowest is the webhook of the configuration that is
	// slowest.
	AttrWebhookSlowest = "webhook.slowest"
	// AttrWebhookClosedShare is the percentage of its calls that the
	// webhook named by AttrWebhookClosedHook failed, so that the request
	// was rejected. A webhook's denial is an answer, not a failure.
	AttrWebhookClosedShare = "webhook.failed.closed.percent"
	AttrWebhookClosedHook  = "webhook.failed.closed.hook"
	// AttrWebhookOpenShare is the percentage of its calls that the
	// webhook named by AttrWebhookOpenHook failed while the failure was
	// ignored.
	AttrWebhookOpenShare = "webhook.failed.open.percent"
	AttrWebhookOpenHook  = "webhook.failed.open.hook"
)

// minWebhookCalls is how many calls a webhook needs in a round before
// its numbers mean anything.
const minWebhookCalls = 5

// webhookStat is one webhook's calls since the previous round.
type webhookStat struct {
	p99                   float64
	calls, closed, opened float64
}

// webhookObservations turns the webhook metrics of one round into
// observations of the webhook configurations that hold those webhooks.
// Every configuration gets one, empty when it had too few calls, so a
// webhook that stopped being called does not keep its last numbers.
func (p *Prober) webhookObservations(
	now, before *planeReading, at time.Time,
) []inventory.Observation {
	if p.cfg.Model == nil {
		return nil
	}
	var out []inventory.Observation
	for _, kind := range []inventory.Kind{
		KindMutatingWebhook, KindValidatingHook,
	} {
		for _, id := range p.cfg.Model.Entities(kind) {
			names, ok := presentAttribute(p.cfg.Model, id,
				AttrWebhookNames)
			if !ok {
				continue
			}
			hooks := strings.Split(names.Value.AsText(), ",")
			out = append(out, inventory.Observation{
				Kind: inventory.Observed, Source: webhookMetricsSource,
				At: at, Entity: id,
				Attributes: webhookAttributes(hooks, now, before),
			})
		}
	}
	return out
}

// webhookAttributes describes a configuration by its webhooks: their
// calls in all, the percentile of the slowest one, and the webhook that
// failed the largest share of its own calls, closed and open apart. A
// busy healthy webhook does not hide a dead one beside it, and the
// slowest webhook is not taken for the failing one.
func webhookAttributes(
	hooks []string, now, before *planeReading,
) map[string]inventory.Value {
	var calls, p99 float64
	slowest := ""
	var closed, opened worstHook
	var closedCalls, openedCalls float64
	judged := false
	for _, hook := range hooks {
		stat, ok := webhookCalls(hook, now, before)
		if !ok {
			continue
		}
		calls += stat.calls
		if stat.p99 > p99 {
			p99, slowest = stat.p99, hook
		}
		closedCalls += stat.closed
		openedCalls += stat.opened
		if stat.calls >= minWebhookCalls {
			judged = true
			closed.offer(hook, 100*stat.closed/stat.calls)
			opened.offer(hook, 100*stat.opened/stat.calls)
		}
	}
	attrs := map[string]inventory.Value{}
	if calls < minWebhookCalls {
		return attrs
	}
	if !judged {
		// No webhook was called enough to be judged alone, but together
		// they were: the share is the configuration's and names none.
		closed.share = 100 * closedCalls / calls
		opened.share = 100 * openedCalls / calls
	}
	attrs[AttrWebhookP99] = inventory.Number(p99 * 1000)
	attrs[AttrWebhookCalls] = inventory.Number(calls)
	attrs[AttrWebhookSlowest] = inventory.Text(slowest)
	attrs[AttrWebhookClosedShare] = inventory.Number(closed.share)
	attrs[AttrWebhookOpenShare] = inventory.Number(opened.share)
	closed.name(attrs, AttrWebhookClosedHook)
	opened.name(attrs, AttrWebhookOpenHook)
	return attrs
}

// worstHook is the webhook that failed the largest share of its own
// calls, and that share in percent.
type worstHook struct {
	hook  string
	share float64
}

func (w *worstHook) offer(hook string, share float64) {
	if share > w.share {
		w.hook, w.share = hook, share
	}
}

// name records the webhook under key when one failed.
func (w worstHook) name(attrs map[string]inventory.Value, key string) {
	if w.hook != "" {
		attrs[key] = inventory.Text(w.hook)
	}
}

// webhookCalls is what one webhook did since the previous reading. It is
// false when the webhook has no call or a counter went backwards.
func webhookCalls(
	hook string, now, before *planeReading,
) (webhookStat, bool) {
	calls := now.counters["webhook/calls/"+hook] -
		before.counters["webhook/calls/"+hook]
	closed := now.counters["webhook/closed/"+hook] -
		before.counters["webhook/closed/"+hook]
	opened := now.counters["webhook/open/"+hook] -
		before.counters["webhook/open/"+hook]
	if calls <= 0 || closed < 0 || opened < 0 {
		return webhookStat{}, false
	}
	stat := webhookStat{calls: calls, closed: closed, opened: opened}
	theta, ok := deltaOf(now.webhooks.get(hook), before.webhooks.get(hook))
	if !ok {
		return webhookStat{}, false
	}
	stat.p99, _ = theta.quantile(0.99)
	return stat, true
}
