package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestEndpointWordsSayWhatKwatchSawFromItsOwnPod(t *testing.T) {
	cases := map[string]struct {
		mode detection.Mode
		want string
	}{
		"slow": {explain.ModeEndpointSlow,
			"connects slowly from kwatch's pod"},
		"untrusted": {explain.ModeEndpointTLS + ".Untrusted",
			"a certificate kwatch does not trust"},
		"handshake": {explain.ModeEndpointTLS + ".Handshake",
			"does not complete a TLS handshake with kwatch"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			words := endpointWords(c.mode)

			assert.Contains(t, words, c.want)
			assert.NotContains(t, strings.ToLower(words), "will")
		})
	}
}

func TestEndpointWordsKeepTheCallClassesOfTheFailingRow(t *testing.T) {
	assert.Equal(t, "refuses connections", endpointWords(
		explain.ModeEndpointFailing+".Refused"))
}

func TestProbeRowsAreWordedAndCategorised(t *testing.T) {
	for _, rule := range []string{explain.RuleExternalEndpointSlow,
		explain.RuleExternalEndpointTLS} {
		assert.Contains(t, causeWords, rule)
		assert.Equal(t, categoryExternal, causeCategories[rule])
	}
}
