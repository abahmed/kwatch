package license

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestRateLimitEpisodeEndsWhenItPasses(t *testing.T) {
	now := time.Date(2026, 12, 9, 14, 0, 0, 0, time.UTC)
	m := &Manager{cfg: Config{Now: func() time.Time { return now }}}

	m.noteRateLimited(5 * time.Minute)
	m.noteRateLimited(6 * time.Minute)

	assert.Equal(t, now.Add(6*time.Minute), m.rateLimitedLocked(now))
	assert.True(t, m.rateLimitedLocked(now.Add(7*time.Minute)).IsZero())
}
