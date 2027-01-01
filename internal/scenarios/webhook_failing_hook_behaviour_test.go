package scenarios

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
)

// The configuration's failing webhook is named by its own share of
// failed calls, not the slower webhook beside it that answers every call
// (before: "Admission webhook audit.guard.example.com fails 100% of its
// calls and fails closed", the slowest webhook's name on the dead one's
// numbers).
func TestFailingWebhookIsNamedNotTheSlowest(t *testing.T) {
	result := replayNamed(t, "webhook-fails-beside-a-slower-hook")

	require.NotEmpty(t, result.Messages)
	named := false
	for i, m := range result.Messages {
		text := notification.Text(m)
		named = named || strings.Contains(text, "deny.guard.example.com")
		assert.NotContains(t, text, "audit.guard.example.com fails",
			"message %d at %s", i, result.Times[i])
	}
	assert.True(t, named, "a message names the failing webhook")
}
