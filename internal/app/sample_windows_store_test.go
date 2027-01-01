package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

func TestSampleWindowStoreRoundTrips(t *testing.T) {
	store := newSampleWindowStore(openTestStore(t))
	at := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	line := "error: dial tcp 10.0.0.5:5432: connect: connection refused"
	failing := kube.SavedWindow{At: at.Add(2 * time.Minute), Errors: 60,
		Burst: true, Pod: "api-1", Turn: 8, Told: line, Missing: "db.shop"}
	failing.Calls = []kube.SavedCall{{Line: line, Since: at, Run: 2}}
	failing.Unresolved = map[string]string{"db.shop": line}
	sample := kube.SavedSample{
		Workload: inventory.CoreID(kube.KindDeployment, "shop", "api"),
		Windows: []kube.SavedWindow{
			{At: at, Errors: 2, Pod: "api-1", Turn: 7}, failing},
	}
	require.NoError(t, store.SaveSamples([]kube.SavedSample{sample}))

	got, err := store.LoadSamples()

	require.NoError(t, err)
	assert.Equal(t, []kube.SavedSample{sample}, got)
}

// A file from before the windows were saved, a value that does not
// decode and a workload that does not parse all load cleanly.
func TestSampleWindowStoreLoadsOldAndCorruptValues(t *testing.T) {
	s := openTestStore(t)
	store := newSampleWindowStore(s)
	got, err := store.LoadSamples()
	require.NoError(t, err)
	assert.Empty(t, got, "an older file has no windows")

	values := storage.StateValues[json.RawMessage](s)
	require.NoError(t, values.Put(stateSampleWindows,
		json.RawMessage(`[1,2]`)))
	got, err = store.LoadSamples()
	require.NoError(t, err)
	assert.Empty(t, got, "an undecodable value restores nothing")

	require.NoError(t, values.Put(stateSampleWindows, json.RawMessage(
		`{"workloads":[{"workload":"nope","windows":[{"errors":1}]}],`+
			`"later":1}`)))
	got, err = store.LoadSamples()
	require.NoError(t, err)
	assert.Empty(t, got, "a workload that does not parse is skipped")
}

func TestSampleWindowStoreWithoutStateFileIsNil(t *testing.T) {
	assert.Nil(t, newSampleWindowStore(nil))
}
