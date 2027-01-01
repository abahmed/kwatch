package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// webhookLines renders admission webhook metric lines, each given
// without the family prefix.
func webhookLines(lines ...string) []byte {
	var out strings.Builder
	for _, line := range lines {
		out.WriteString("apiserver_admission_webhook_" + line + "\n")
	}
	return []byte(out.String())
}

// A policy webhook that answers every call and denies some creates
// fails none of its calls. The API server counts a denial as a rejected
// request with the webhook's own code (403 here); only the rejection
// count, by error type, tells a denial from a call that failed.
func TestWebhookPolicyDenialsAreNotFailedCalls(t *testing.T) {
	r := scanControlPlane(webhookLines(
		`request_total{code="200",name="policy.example",`+
			`rejected="false"} 60`,
		`request_total{code="403",name="policy.example",`+
			`rejected="true"} 40`,
		`rejection_count{error_type="no_error",name="policy.example",`+
			`rejection_code="403"} 40`))

	assert.Equal(t, 100.0, r.counters["webhook/calls/policy.example"])
	assert.Zero(t, r.counters["webhook/closed/policy.example"],
		"a denial is the webhook's answer, not a failed call")
	assert.Zero(t, r.counters["webhook/open/policy.example"])
}

// A fail-closed webhook that both denies and cannot be called: only the
// calls that failed count as failed closed.
func TestWebhookCallErrorsOfAFailClosedHookAreCounted(t *testing.T) {
	r := scanControlPlane(webhookLines(
		`request_total{code="200",name="guard.example",`+
			`rejected="false"} 70`,
		`request_total{code="403",name="guard.example",`+
			`rejected="true"} 10`,
		`request_total{code="503",name="guard.example",`+
			`rejected="true"} 20`,
		`rejection_count{error_type="no_error",name="guard.example",`+
			`operation="CREATE",rejection_code="403"} 10`,
		`rejection_count{error_type="calling_webhook_error",`+
			`name="guard.example",operation="CREATE",`+
			`rejection_code="503"} 15`,
		`rejection_count{error_type="calling_webhook_error",`+
			`name="guard.example",operation="UPDATE",`+
			`rejection_code="503"} 5`,
		`rejection_count{error_type="apiserver_internal_error",`+
			`name="guard.example",rejection_code="0"} 3`))

	assert.Equal(t, 100.0, r.counters["webhook/calls/guard.example"])
	assert.Equal(t, 20.0, r.counters["webhook/closed/guard.example"])
	assert.Zero(t, r.counters["webhook/open/guard.example"])
}

// webhookStatLines are the calls of one webhook: calls in all, closed of
// them failed and refused, the rest answered within 5ms when fast,
// otherwise between 5ms and 50ms.
func webhookStatLines(
	r *planeReading, hook string, calls, closed float64, fast bool,
) {
	r.counters["webhook/calls/"+hook] = calls
	r.counters["webhook/closed/"+hook] = closed
	under5ms := 0.0
	if fast {
		under5ms = calls
	}
	r.webhooks.add(hook, "_bucket", "0.005", under5ms)
	r.webhooks.add(hook, "_bucket", "0.05", calls)
	r.webhooks.add(hook, "_bucket", "1", calls)
	r.webhooks.add(hook, "_count", "", calls)
}

func emptyPlane() *planeReading {
	return &planeReading{counters: map[string]float64{},
		webhooks: histogramReading{}}
}

// One configuration, two webhooks: a healthy one answering in about
// 30ms and a dead one whose calls are refused at once. The failing
// webhook is named by its own share of failed calls, apart from the
// slowest one.
func TestWebhookFailuresNameTheFailingHookNotTheSlowest(t *testing.T) {
	now := emptyPlane()
	webhookStatLines(now, "healthy.example", 100, 0, false)
	webhookStatLines(now, "dead.example", 100, 100, true)

	attrs := webhookAttributes(
		[]string{"healthy.example", "dead.example"}, now, emptyPlane())

	assert.Equal(t, "healthy.example", attrs[AttrWebhookSlowest].AsText())
	assert.Equal(t, "dead.example", attrs[AttrWebhookClosedHook].AsText())
	closed, _ := attrs[AttrWebhookClosedShare].AsNumber()
	assert.InDelta(t, 100.0, closed, 0.001)
	calls, _ := attrs[AttrWebhookCalls].AsNumber()
	assert.InDelta(t, 200.0, calls, 0.001)
}

// A busy healthy webhook does not dilute a dead one below the limit.
func TestWebhookFailuresAreNotDilutedByABusyHook(t *testing.T) {
	now := emptyPlane()
	webhookStatLines(now, "healthy.example", 1000, 0, false)
	webhookStatLines(now, "dead.example", 100, 100, true)

	attrs := webhookAttributes(
		[]string{"healthy.example", "dead.example"}, now, emptyPlane())

	closed, _ := attrs[AttrWebhookClosedShare].AsNumber()
	assert.InDelta(t, 100.0, closed, 0.001)
	assert.Equal(t, "dead.example", attrs[AttrWebhookClosedHook].AsText())
}

// A webhook with too few calls says nothing about its failures, and a
// configuration where nothing failed names no failing webhook.
func TestWebhookFailuresNeedEnoughCallsOfTheHook(t *testing.T) {
	now := emptyPlane()
	webhookStatLines(now, "healthy.example", 100, 0, false)
	webhookStatLines(now, "rare.example", 2, 2, true)

	attrs := webhookAttributes(
		[]string{"healthy.example", "rare.example"}, now, emptyPlane())

	closed, _ := attrs[AttrWebhookClosedShare].AsNumber()
	assert.Zero(t, closed)
	assert.Empty(t, attrs[AttrWebhookClosedHook].AsText())
	assert.Empty(t, attrs[AttrWebhookOpenHook].AsText())
}

// Webhooks with few calls each are judged together: a configuration
// whose every call failed is not one without failures.
func TestWebhooksWithFewCallsEachAreJudgedTogether(t *testing.T) {
	now := emptyPlane()
	webhookStatLines(now, "one.example", 4, 4, true)
	webhookStatLines(now, "two.example", 4, 2, true)

	attrs := webhookAttributes(
		[]string{"one.example", "two.example"}, now, emptyPlane())

	closed, _ := attrs[AttrWebhookClosedShare].AsNumber()
	assert.InDelta(t, 75.0, closed, 0.001)
	assert.Empty(t, attrs[AttrWebhookClosedHook].AsText(),
		"the share is no single webhook's")
}
