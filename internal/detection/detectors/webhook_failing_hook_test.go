package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A configuration with a healthy webhook, the slowest at 50ms, and a
// dead one refused at once: the finding names the dead webhook by its
// own share of failed calls, and leaves out the healthy one's latency.
func TestWebhookRejectingNamesTheFailingHookNotTheSlowest(t *testing.T) {
	m, id := hookModel(numbers(kube.AttrWebhookP99, 49.55,
		kube.AttrWebhookCalls, 200.0,
		kube.AttrWebhookSlowest, "healthy.example",
		kube.AttrWebhookClosedShare, 100.0,
		kube.AttrWebhookClosedHook, "dead.example",
		kube.AttrWebhookOpenShare, 0.0))

	got := loadFindings(WebhookCalls{}, m, id, hookFailSustain)

	require.Len(t, got, 1)
	assert.Equal(t, "Admission webhook dead.example fails 100% of its "+
		"calls and fails closed: those requests are refused",
		got[0].Summary)
	for _, ev := range got[0].Evidence {
		assert.NotEqual(t, "p99 per call", ev.Label,
			"the latency is the healthy webhook's")
	}
}

// Failure numbers without the failing webhook's name name the
// configuration, never the slowest webhook.
func TestWebhookFailingWithoutItsNameNamesTheConfiguration(t *testing.T) {
	m, id := hookModel(numbers(kube.AttrWebhookClosedShare, 0.0,
		kube.AttrWebhookOpenShare, 60.0,
		kube.AttrWebhookSlowest, "healthy.example"))

	got := loadFindings(WebhookCalls{}, m, id, hookSlowSustain)

	require.Len(t, got, 1)
	assert.Equal(t, "WebhookFailingOpen", got[0].Reason)
	assert.Equal(t, detection.Info, got[0].Severity)
	assert.Contains(t, got[0].Summary, "Admission webhook policy fails")
}

// A webhook that fails open is named by its own name too.
func TestWebhookFailingOpenNamesTheFailingHook(t *testing.T) {
	m, id := hookModel(numbers(kube.AttrWebhookClosedShare, 0.0,
		kube.AttrWebhookOpenShare, 100.0,
		kube.AttrWebhookOpenHook, "mpod.example",
		kube.AttrWebhookSlowest, "vpod.example"))

	got := loadFindings(WebhookCalls{}, m, id, hookSlowSustain)

	require.Len(t, got, 1)
	assert.Contains(t, got[0].Summary, "Admission webhook mpod.example "+
		"fails 100% of its calls")
}
