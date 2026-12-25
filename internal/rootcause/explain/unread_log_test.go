package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A crash that left no line, beside a Service that just lost its last
// backend, is not blamed on the crashing workload; a line, or a Service
// that was empty long before, leaves the blame where it was.
func TestAWordlessCrashBesideAnOutageStaysUnknown(t *testing.T) {
	for name, tc := range map[string]struct {
		line  string
		empty time.Duration
		blind bool
	}{
		"no line":         {empty: time.Minute, blind: true},
		"a line":          {line: "panic: nil map", empty: time.Minute},
		"empty for hours": {empty: 5 * time.Hour},
	} {
		f := newFixture(t)
		api := f.workload("shop", "api", 1)[0]
		f.workload("shop", "db", 1)
		service := inventory.CoreID(kube.KindService, "shop", "db")
		f.add(service)
		slice := inventory.CoreID(kube.KindEndpointSlice, "shop", "db-1")
		f.relate(slice, inventory.Backs, service)
		f.setAttrs(slice, attrs{
			kube.AttrEndpointsReady: inventory.Number(0)})
		found := detection.Finding{Entity: api, Mode: detection.ModeCrashLoop,
			Health: detection.Failing, Since: t0.Add(tc.empty)}
		if tc.line != "" {
			found.Evidence = []detection.Evidence{{
				Label: detection.EvidenceError, Value: tc.line}}
		}
		f.findings[api] = []detection.Finding{found}
		c := candidateOf(inventory.CoreID(kube.KindDeployment, "shop",
			"api"), selfRow, "", api)
		if got := newView(f.snapshot()).blindToUnreadCall(c.c, nil); got !=
			tc.blind {
			t.Errorf("%s: blind = %v, want %v", name, got, tc.blind)
		}
	}
}
