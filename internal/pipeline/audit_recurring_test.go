package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

// Each return of an incident that keeps coming back says its count
// ("4th time"), so two returns are not one unchanged update.
func TestFailingAgainUpdatesCarryTheirCount(t *testing.T) {
	again := func(n int) string {
		return contentHash(incident.Decision{
			Incident: incident.Incident{Digest: "abc", RepeatCount: n},
			Reason:   incident.ReasonFailingAgain})
	}
	material := contentHash(incident.Decision{
		Incident: incident.Incident{Digest: "abc", RepeatCount: 4},
		Reason:   incident.ReasonMaterialChange})

	assert.NotEqual(t, again(4), again(5))
	assert.Equal(t, again(4), again(4))
	assert.NotEqual(t, material, again(4))
}
