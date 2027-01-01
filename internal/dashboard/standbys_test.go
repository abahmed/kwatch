package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStatusSaysWhereTheStandbysStand(t *testing.T) {
	s := newTestServer()
	got, _ := readKwatch(t, s)
	assert.Nil(t, got.Standbys, "no standbys configured")

	want := Standbys{Primary: "kwatch-a", Configured: 2, Synced: 1}
	s.SetStandbys(func() Standbys { return want })

	got, _ = readKwatch(t, s)
	assert.Equal(t, &want, got.Standbys)
}

func TestStatusSaysWhereTheReplicasRun(t *testing.T) {
	s := newTestServer()
	want := Standbys{Primary: "kwatch-0", Configured: 1, Synced: 1,
		Zones: []string{"eu-west-1b"},
		Warning: "All 2 replicas run in zone eu-west-1b, the cluster's " +
			"only zone; a zone outage stops kwatch."}
	s.SetStandbys(func() Standbys { return want })

	got, body := readKwatch(t, s)
	assert.Equal(t, &want, got.Standbys)
	assert.Contains(t, body, `"warning":"All 2 replicas run in zone`)
}

func TestStatusLeavesOutUnknownZones(t *testing.T) {
	s := newTestServer()
	s.SetStandbys(func() Standbys {
		return Standbys{Primary: "kwatch-0", Configured: 1}
	})
	_, body := readKwatch(t, s)
	assert.NotContains(t, body, `"zones"`)
	assert.NotContains(t, body, `"warning"`)
}
