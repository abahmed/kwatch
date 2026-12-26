package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stateOfALongRun is a store that holds the incident of an earlier run.
func stateOfALongRun(t *testing.T, start time.Time) *memStore {
	t.Helper()
	earlier, _ := coldHarness(t, start)
	earlier.run(start.Add(90*time.Second), 10*time.Second)
	records := earlier.engine.deps.Incidents.Export()
	require.Len(t, records, 1)
	return &memStore{records: records,
		prints: map[string]string{"pod/shop/queue-a": "v1"}}
}

func TestAStartRestoresTheIncidentsOfTheEarlierRun(t *testing.T) {
	start := time.Date(2026, 9, 29, 9, 0, 0, 0, time.UTC)
	store := stateOfALongRun(t, start)
	h := newHarnessWith(t, start.Add(time.Hour), func(d *Dependencies) {
		d.Store = store
	})

	require.NoError(t, h.engine.restore())

	assert.Len(t, h.engine.deps.Incidents.Incidents(), 1)
	assert.NotNil(t, h.engine.storage.incidents)
}
