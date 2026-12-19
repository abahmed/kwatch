package replay_test

import (
	"context"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// Run binds the stale window to the simulated clock: a window that
// spans the whole replay reads stale at every tick, and one that ended
// before it began reads fresh.
func TestRunBindsTheStaleWindowToTheSimulatedClock(t *testing.T) {
	log := readBytes(t, recordRollout(t, 5*time.Minute))
	over := &replay.StaleWindow{From: log.Start.Add(-2 * time.Hour),
		To: log.Start.Add(-time.Hour)}
	for _, tc := range []struct {
		name string
		w    *replay.StaleWindow
		want bool
	}{
		{"spanning", &replay.StaleWindow{From: log.Start,
			To: log.Start.Add(24 * time.Hour)}, false},
		{"ended before", over, true},
	} {
		ticks := 0
		opts := replay.Options{Tail: 10 * time.Minute, Stale: tc.w,
			Every: time.Minute,
			Tick: func(time.Time) {
				ticks++
				if got := tc.w.Fresh("pod"); got != tc.want {
					t.Errorf("%s: fresh = %v, want %v",
						tc.name, got, tc.want)
				}
			}}
		if _, err := replay.Run(context.Background(), log,
			newDependencies(), opts); err != nil {
			t.Fatal(err)
		}
		if ticks == 0 {
			t.Fatalf("%s: no ticks", tc.name)
		}
	}
}
