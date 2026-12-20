package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// A tool object that reports its own failed condition failed for that,
// not for having been made: its creation is not one of its changes. An
// edit of it, or the creation of an object whose failure is only a
// symptom or of another mode, still is.
func TestCreationOfASelfReportingObjectIsNoChange(t *testing.T) {
	cert := inventory.NewEntityID("cert-manager.io", "certificate", "shop",
		"tls")
	cases := map[string]struct {
		mode    detection.Mode
		symptom bool
		paths   []string
		want    int
	}{
		"own condition, created": {detection.ModeCondition, false, nil, 0},
		"own condition, edited": {detection.ModeCondition, false,
			[]string{"spec.dnsNames"}, 1},
		"symptom only, created": {detection.ModeCondition, true, nil, 1},
		"other mode, created":   {"Unavailable", false, nil, 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.add(cert)
			f.change(cert, 0, tc.paths...)
			f.findings[cert] = []detection.Finding{{Entity: cert,
				Mode: tc.mode, Health: failingH, Symptom: tc.symptom,
				Since: t0.Add(time.Minute)}}
			got := newView(f.snapshot()).changesOf(cert)
			if len(got) != tc.want {
				t.Fatalf("changes = %+v, want %d", got, tc.want)
			}
		})
	}
}
