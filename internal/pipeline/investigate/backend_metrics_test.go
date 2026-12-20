package investigate

import (
	"testing"
	"time"
)

func TestDurationTextDropsZeroUnits(t *testing.T) {
	for in, want := range map[time.Duration]string{
		time.Hour: "1h", 30 * time.Minute: "30m",
		90 * time.Minute: "1h30m", 2 * time.Hour: "2h",
		45 * time.Second: "45s", 10 * time.Second: "10s", time.Minute: "1m",
	} {
		if got := durationText(in); got != want {
			t.Errorf("durationText(%v) = %q, want %q", in, got, want)
		}
	}
}
