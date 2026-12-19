package scenarios

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/pipeline"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/storage"
)

// TestScenarioRestoreKeepsEveryRecord checks that the incident state a
// stopped kwatch leaves in its state file survives a restore: the
// records a first session saved at each cut, restored into a manager
// and exported again, are the same records. State that is saved but not
// restored (or restored but not saved) shows here as a changed field
// before it shows as a changed message in TestScenarioRestoreParity.
// The sample is the one of that test (KWATCH_RESTORE_SAMPLE).
func TestScenarioRestoreKeepsEveryRecord(t *testing.T) {
	every, err := restoreSample(os.Getenv("KWATCH_RESTORE_SAMPLE"))
	require.NoError(t, err)
	for _, s := range restoreScenarios(t) {
		if !restoreSampled(s.name, every) {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			log, e, full := replayScenario(t, s.dir, s.name)
			for _, cut := range restoreCuts(log, e, full) {
				saved := savedRecords(t, log, e, cut)
				if len(saved) == 0 {
					continue
				}
				assert.Equal(t, recordsJSON(t, saved),
					recordsJSON(t, restoredRecords(saved)), cut.name)
			}
		})
	}
}

// savedRecords are the incident records the first session of a restart
// at cut leaves in its state file.
func savedRecords(
	t *testing.T, log replay.Log, e expectation, cut restoreCut,
) []incident.Record {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.db")
	first := session{
		log:  replay.Log{Start: log.Start, Entries: log.Entries[:cut.index]},
		warm: e.options(log.Start).SyncAt.IsZero(),
	}
	first.opts = sessionOptions(first.log, cut.at)
	first.opts.SyncAt = e.options(log.Start).SyncAt
	runSession(t, path, e, first)
	file, err := storage.Open(path, storage.Options{
		Now: newStoreClock(cut.at).now})
	require.NoError(t, err)
	defer func() { require.NoError(t, file.Close()) }()
	records, err := pipeline.NewIncidentStore(file).LoadIncidents()
	require.NoError(t, err)
	return roundTripped(records)
}

// roundTripped keeps the records that restore as they were saved. A
// resolved or settling one, and one held for its announcement, restore
// changed on purpose (restore_reasons.go awaitedReasons, persist.go
// restoreDefaults): nothing is awaited from them.
func roundTripped(records []incident.Record) []incident.Record {
	var out []incident.Record
	for _, r := range records {
		switch {
		case r.Held, r.State == incident.Resolved,
			r.State == incident.Settling:
		default:
			out = append(out, r)
		}
	}
	return out
}

// restoredRecords restores records into a new manager and exports it.
func restoredRecords(records []incident.Record) []incident.Record {
	m := incident.NewManager(incident.Config{}, nil)
	m.Restore(records, time.Time{})
	out := m.Export()
	for i := range out {
		// A record saved with no member and no reasons restores
		// waiting for its root reasons and saves them as Reasons:
		// derived, not lost.
		if i < len(records) && len(records[i].Reasons) == 0 {
			out[i].Reasons = nil
		}
	}
	return out
}

// recordsJSON is how records are compared: as the state file holds them.
func recordsJSON(t *testing.T, records []incident.Record) string {
	t.Helper()
	data, err := json.MarshalIndent(records, "", " ")
	require.NoError(t, err)
	return string(data)
}
