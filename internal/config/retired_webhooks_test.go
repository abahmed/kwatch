package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestARetiredTeamsConnectorIsFlaggedWithoutItsAddress(t *testing.T) {
	const secret = "0a1b2c3d"
	cfg := &Config{Alert: map[string]map[string]interface{}{
		"teams/platform": {"webhook": "https://contoso.webhook.office.com/" +
			"webhookb2/" + secret},
		"teamsworkflow": {"webhook": "https://outlook.office.com/webhook/" +
			secret},
		"teams": {"webhook": "https://example.com/workflows/" + secret},
		"slack": {"webhook": "https://contoso.webhook.office.com/x"},
	}}

	warnings := retiredWebhookWarnings(cfg)

	require.Len(t, warnings, 2)
	assert.Contains(t, warnings[0], "alert.teams/platform.webhook")
	assert.Contains(t, warnings[1], "alert.teamsworkflow.webhook")
	assert.NotContains(t, warnings[0]+warnings[1], secret)
}
