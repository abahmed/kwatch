package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeveralChannelsOfOneProvider(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Alert = map[string]map[string]interface{}{
		"slack":            {"webhook": "https://hooks.example.test/a"},
		"slack/customer-a": {"webhok": "x", "fallback": "slack"},
	}

	assert.Empty(t, unknownProviders(cfg))
	assert.Empty(t, validateFallbacks(cfg))
	assert.Empty(t, validateChannelNames(cfg))
	warnings := unknownProviderOptionWarnings(cfg)
	require.Len(t, warnings, 1)
	assert.Contains(t, warnings[0], "alert.slack/customer-a.webhok is "+
		"not a slack option")
}

func TestFallbackNamesTheExactChannel(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Alert = map[string]map[string]interface{}{
		"slack/a": {"fallback": "slack/b"}}

	assert.Len(t, validateFallbacks(cfg), 1)
}

func TestChannelLabelsAreChecked(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Alert = map[string]map[string]interface{}{"slack/Team B": {}}

	errs := errorTexts(validateChannelNames(cfg))

	require.Len(t, errs, 1)
	assert.Contains(t, errs[0], "slack/team-a")
}

func TestLabelledChannelKeepsItsSecretsInFiles(t *testing.T) {
	err := validateSecretReferences("alert:\n  slack/customer-a:\n" +
		"    webhook: https://hooks.example.test/a\n")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "alert.slack/customer-a.webhook")
}
