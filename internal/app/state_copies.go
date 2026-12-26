package app

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// stateCopyPrefix starts the name of the copies of the state file
	// that the commands of 1.x made.
	stateCopyPrefix = "state.edition"
	// stateCopyMaxAge is how old a copy must be to count as left behind.
	stateCopyMaxAge = 10 * time.Minute
)

// sweepStateCopies removes the copies that interrupted commands of 1.x
// left next to the state file. Each is as large as the state file and
// nothing else deletes it, so on a small volume a few of them leave no
// room for the state itself.
func sweepStateCopies(statePath string, now time.Time) {
	dir := filepath.Dir(statePath)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() ||
			!strings.HasPrefix(entry.Name(), stateCopyPrefix) {
			continue
		}
		info, err := entry.Info()
		if err != nil || now.Sub(info.ModTime()) < stateCopyMaxAge {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
