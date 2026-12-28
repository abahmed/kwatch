package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func plantFile(t *testing.T, path string, modified time.Time) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte("copy"), 0o600))
	require.NoError(t, os.Chtimes(path, modified, modified))
}

// A command of 1.x that was cut off leaves its copy of the state file
// behind. The start removes it, and no other file.
func TestSweepStateCopiesRemovesOnlyOldCopies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.db")
	stale, fresh := filepath.Join(filepath.Dir(path), stateCopyPrefix+"111"),
		filepath.Join(filepath.Dir(path), stateCopyPrefix+"222")
	plantFile(t, path, stateNow.Add(-time.Hour))
	plantFile(t, stale, stateNow.Add(-time.Hour))
	plantFile(t, fresh, stateNow.Add(-time.Minute))

	sweepStateCopies(path, stateNow)

	require.NoFileExists(t, stale)
	require.FileExists(t, fresh)
	require.FileExists(t, path)
}

func TestSweepStateCopiesToleratesAMissingDirectory(t *testing.T) {
	sweepStateCopies(
		filepath.Join(t.TempDir(), "gone", "state.db"), stateNow)
}
