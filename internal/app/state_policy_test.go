package app

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/storage"
)

func TestStatePolicyDefaultsWhenUnset(t *testing.T) {
	got := statePolicy(config.StateConfig{})
	want := storage.DefaultPolicy()
	if got.SizeCap != want.SizeCap ||
		got.Retention[storage.Flight] != want.Retention[storage.Flight] {
		t.Fatalf("unset policy differs from the default: %+v", got)
	}
	if incidentRemember(config.StateConfig{}) != incident.DefaultRemember {
		t.Fatal("unset incident retention must keep the default")
	}
}

func TestStatePolicyAppliesConfiguredValues(t *testing.T) {
	cfg := config.StateConfig{
		Retention: config.StateRetention{
			Incidents: "240h", Changes: "48h",
			Evidence: "100h", Recording: "12h",
		},
		MaxSizeMiB: 1024,
	}
	p := statePolicy(cfg)
	if p.Retention[storage.Changes] != 48*time.Hour ||
		p.Retention[storage.Evidence] != 100*time.Hour ||
		p.Retention[storage.Flight] != 12*time.Hour {
		t.Fatalf("retention not applied: %+v", p.Retention)
	}
	if p.SizeCap != 1024<<20 || p.EvidenceCap != 256<<20 {
		t.Fatalf("size not applied: %d %d", p.SizeCap, p.EvidenceCap)
	}
	if incidentRemember(cfg) != 240*time.Hour {
		t.Fatal("incident retention not applied")
	}
}

// TestStatePolicySizeScalesHistoryCaps: maxSizeMiB keeps more (or less)
// history only when the class caps follow it. Twice the default size
// keeps twice the timeline, changes and flight recording; half keeps half.
func TestStatePolicySizeScalesHistoryCaps(t *testing.T) {
	def := storage.DefaultPolicy()
	for _, tc := range []struct {
		mib      int
		num, den int64
	}{{1024, 2, 1}, {256, 1, 2}, {512, 1, 1}} {
		p := statePolicy(config.StateConfig{MaxSizeMiB: tc.mib})
		for name, pair := range map[string][2]int64{
			"timeline": {p.TimelineCap, def.TimelineCap},
			"changes":  {p.ChangesCap, def.ChangesCap},
			"flight":   {p.FlightCap, def.FlightCap},
		} {
			if want := pair[1] * tc.num / tc.den; pair[0] != want {
				t.Errorf("maxSizeMiB %d: %s cap %d, want %d",
					tc.mib, name, pair[0], want)
			}
		}
	}
}
