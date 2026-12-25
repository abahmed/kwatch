package compose

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/incident"
)

func TestReleaseNumbersStandSideBySide(t *testing.T) {
	assert.Empty(t, releaseNumberSentences(caseFacts{}))
	assert.Empty(t, releaseNumberSentences(caseFacts{
		release: &incident.ReleaseNumbers{}}))
	const mi = 1 << 20
	got := releaseNumberSentences(caseFacts{
		release: &incident.ReleaseNumbers{
			Since:     time.Date(2026, 1, 1, 10, 5, 0, 0, time.UTC),
			Memory:    &incident.BeforeAfter{Before: 200 * mi, After: 1536 * mi},
			Throttled: &incident.BeforeAfter{Before: 1, After: 40},
			Errors:    &incident.BeforeAfter{Before: 0.2, After: 12},
		}})
	assert.Len(t, got, 1)
	assert.Equal(t, "Since its release at 10:05 UTC, each pod uses 1.5Gi "+
		"of memory (was 200Mi), is throttled 40% of the time (was 1%) and "+
		"logs 12 error lines a minute (was 0.2).", got[0].text)
}
