package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/clock"
)

// Run loads config and wires all monitors, then runs until shutdown.
func Run() int {
	return RunWithClock(clock.RealClock{}.Now)
}

// RunWithClock runs kwatch with an injected clock, primarily for deterministic
// integration tests and embedded callers.
//
// The license decides whether kwatch watches the cluster. When that
// changes, the leader session ends and kwatch rebuilds in process, so the
// pod never restarts for it.
func RunWithClock(now func() time.Time) int {
	sweepStateCopies(StatePath(), now())
	return newGenerationEnv(now).runAll()
}
