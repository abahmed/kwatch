package inventory

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A tombstone restored at start answers what the deletion handed over,
// until the object is listed again.
func TestRestoreGoneKeepsTheDeletedAttributes(t *testing.T) {
	m := NewModel(Options{})
	id := CoreID("rolebinding", "shop", "api-config-reader")
	at := time.Date(2026, 9, 29, 10, 1, 0, 0, time.UTC)
	m.RestoreGone(id, at, map[string]Value{"rbac.accounts": Text("shop/api")})

	value, ok := m.GoneAttribute(id, "rbac.accounts")
	require.True(t, ok)
	assert.Equal(t, "shop/api", value.AsText())
	assert.False(t, m.Exists(id))
	assert.Equal(t, "shop/api",
		m.GoneAttributes(id)["rbac.accounts"].AsText())

	_, err := m.Apply(Observation{Kind: Observed, Source: "test",
		At: at.Add(time.Minute), Entity: id})
	require.NoError(t, err)
	_, ok = m.GoneAttribute(id, "rbac.accounts")
	assert.False(t, ok, "an object listed again has no tombstone")
	assert.Nil(t, m.GoneAttributes(id))
}

// A present object is left alone.
func TestRestoreGoneLeavesAPresentObject(t *testing.T) {
	m := NewModel(Options{})
	id := CoreID("rolebinding", "shop", "api-config-reader")
	at := time.Date(2026, 9, 29, 10, 1, 0, 0, time.UTC)
	_, err := m.Apply(Observation{Kind: Observed, Source: "test", At: at,
		Entity: id})
	require.NoError(t, err)
	m.RestoreGone(id, at, map[string]Value{"rbac.accounts": Text("x")})
	assert.True(t, m.Exists(id))
	_, ok := m.GoneAttribute(id, "rbac.accounts")
	assert.False(t, ok)
}
