package config

import "testing"

func TestValidateStateAcceptsDefaultsAndRanges(t *testing.T) {
	cfg := &Config{State: StateConfig{
		Retention:  StateRetention{Incidents: "336h", Recording: "24h"},
		MaxSizeMiB: 1024,
	}}
	if errs := validateState(cfg); len(errs) != 0 {
		t.Fatalf("valid state rejected: %v", errs)
	}
	if errs := validateState(&Config{}); len(errs) != 0 {
		t.Fatalf("empty state rejected: %v", errs)
	}
}

func TestValidateStateRejectsOutOfRange(t *testing.T) {
	for name, st := range map[string]StateConfig{
		"short incidents": {Retention: StateRetention{Incidents: "1m"}},
		"long changes":    {Retention: StateRetention{Changes: "9999h"}},
		"bad duration":    {Retention: StateRetention{Evidence: "week"}},
		"long recording":  {Retention: StateRetention{Recording: "720h"}},
		"small size":      {MaxSizeMiB: 10},
		"huge size":       {MaxSizeMiB: 100000},
	} {
		if errs := validateState(&Config{State: st}); len(errs) == 0 {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestStateRetentionForUnsetIsZero(t *testing.T) {
	var r StateRetention
	if r.IncidentsFor() != 0 || r.RecordingFor() != 0 {
		t.Fatal("unset retention must read as the default (zero)")
	}
	r.Changes = "48h"
	if r.ChangesFor().Hours() != 48 {
		t.Fatalf("ChangesFor = %v", r.ChangesFor())
	}
}
