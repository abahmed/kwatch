package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
)

func TestOnlyWatchedFindingsNeedNoLongSettle(t *testing.T) {
	logged := detection.Key{Reason: reasons.LogCallsFailing}
	address := detection.Key{Reason: reasons.ServiceAddressWrong}
	crash := detection.Key{Reason: reasons.Error}
	members := func(keys ...detection.Key) map[detection.Key]detection.Finding {
		out := map[detection.Key]detection.Finding{}
		for _, key := range keys {
			out[key] = detection.Finding{}
		}
		return out
	}

	assert.True(t, onlyWatched(&Incident{Tier: Notify,
		Members: members(logged, address)}))
	assert.False(t, onlyWatched(&Incident{Tier: Notify,
		Members: members(logged, crash)}))
	assert.False(t, onlyWatched(&Incident{Tier: Notify}))
	risky := members(logged)
	risky[detection.Key{Reason: reasons.RiskNoMemoryLimit}] =
		detection.Finding{Advisory: true}
	assert.True(t, onlyWatched(&Incident{Tier: Notify, Members: risky}))
	assert.False(t, onlyWatched(&Incident{Tier: Page,
		Members: members(logged)}))
}
