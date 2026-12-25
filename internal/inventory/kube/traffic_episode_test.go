package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var trafficStart = time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

// rounds feeds one failed count per minute and returns the episode.
func rounds(failed ...float64) *episode {
	e := &episode{}
	for i, n := range failed {
		now := trafficStart.Add(time.Duration(i+1) * time.Minute)
		e.observe(trafficCounts{requests: 10, errors: n}, nil,
			trafficStart, now.Add(-time.Minute), now)
	}
	return e
}

func TestTrafficEpisodeOnsetNeedsAQuietPast(t *testing.T) {
	quiet := make([]float64, 20)
	began := rounds(append(quiet, 3, 3)...)
	assert.Equal(t, trafficStart.Add(20*time.Minute), began.since)
	assert.True(t, rounds(3, 3, 3).since.IsZero(),
		"failing when first read: no onset seen")
	assert.True(t, rounds(append(quiet, 3)...).since.IsZero(),
		"one failed round is no onset yet")
}

func TestTrafficEpisodeTrickleNeverBegins(t *testing.T) {
	quiet := make([]float64, 20)
	trickle := append(quiet, 1, 0, 0, 0, 0, 0, 0, 0, 1, 1)
	assert.True(t, rounds(trickle...).since.IsZero())
}

func TestTrafficEpisodeEndsAfterHold(t *testing.T) {
	e := rounds(2, 0, 0, 0, 0, 0, 0, 0)
	assert.True(t, e.lastFail.IsZero())
	assert.Zero(t, e.total)
}
