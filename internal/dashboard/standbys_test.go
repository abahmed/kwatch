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
