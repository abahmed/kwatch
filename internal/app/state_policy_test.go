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
