package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

func TestKeptLogStoreRoundTrips(t *testing.T) {
	store := newKeptLogStore(openTestStore(t))
	at := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	kept := kube.KeptLog{Container: kube.ContainerID("shop", "job-1", "app"),
		Previous: true, At: at, Lines: []string{"panic: boom"}}
	require.NoError(t, store.SaveKept([]kube.KeptLog{kept}))

	got, err := store.LoadKept()

	require.NoError(t, err)
	assert.Equal(t, []kube.KeptLog{kept}, got)
}

// A file from before the kept lines were saved, a value that does not
// decode and a container that does not parse all load cleanly.
func TestKeptLogStoreLoadsOldAndCorruptValues(t *testing.T) {
	s := openTestStore(t)
	store := newKeptLogStore(s)
	got, err := store.LoadKept()
	require.NoError(t, err)
	assert.Empty(t, got, "an older file has no kept lines")

	values := storage.StateValues[json.RawMessage](s)
	require.NoError(t, values.Put(stateKeptLogs, json.RawMessage(`[1,2]`)))
	got, err = store.LoadKept()
	require.NoError(t, err)
	assert.Empty(t, got, "an undecodable value restores nothing")

	require.NoError(t, values.Put(stateKeptLogs, json.RawMessage(
		`{"logs":[{"container":"nope","lines":["x"]}],"later":1}`)))
	got, err = store.LoadKept()
	require.NoError(t, err)
	assert.Empty(t, got, "a container that does not parse is skipped")
}

func TestKeptLogStoreWithoutStateFileIsNil(t *testing.T) {
	assert.Nil(t, newKeptLogStore(nil))
}
