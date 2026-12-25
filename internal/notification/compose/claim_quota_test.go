package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestClaimQuotaSaysWhatFits(t *testing.T) {
	assert.Empty(t, claimQuotaSentences(caseFacts{}))
	q := &incident.ClaimQuota{Claim: "data", Quota: "storage",
		Hard: 4 << 30, Used: 3 << 30}
	got := claimQuotaSentences(caseFacts{claimQuota: q})
	assert.Equal(t, "Claim data does not exist. Quota storage refuses any "+
		"claim over 1Gi there.", got[0].text)
	named := caseFacts{claimQuota: q}
	named.p.Cause = &rootcause.CauseRecord{Rule: claimRow,
		Mode: explain.ModeMissing}
	assert.Equal(t, "Quota storage refuses any claim over 1Gi there.",
		claimQuotaSentences(named)[0].text)
	q.RefusedAt = time.Date(2026, 1, 1, 7, 2, 0, 0, time.UTC)
	got = claimQuotaSentences(caseFacts{claimQuota: q})
	assert.Contains(t, got[0].text,
		"; the API server last refused to create a claim at 07:02 UTC.")
}
