package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestGatewaySentenceQuotesTheCount(t *testing.T) {
	id := inventory.CoreID(kube.KindService, "shop", "admin")
	f := caseFacts{members: []detection.Finding{{Entity: id,
		Mode: detection.ModeRequestsFailing,
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceGatewayCount, Value: "5 of 9"},
			{Label: detection.EvidenceGatewayKinds, Value: "404 5"}}}}}
	got := gatewaySentences(f)
	require.Len(t, got, 1)
	assert.Equal(t, "At the gateway, 5 of 9 requests to Service admin "+
		"in shop failed (404 5).", got[0].text)
	assert.True(t, onlyFailsRequests(f, id))
	assert.Empty(t, gatewaySentences(caseFacts{}))
}
