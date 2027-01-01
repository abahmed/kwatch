package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A liveness probe allows 30 seconds plus slack. A container that runs
// longer than that, now or in its last run, answered on the probe's
// port; one whose status still shows a run that began before its last
// kill is a stale status, not a long run.
func TestRanPastLivenessReadsTheCurrentRun(t *testing.T) {
	f := newFixture(t)
	pods := f.workload("shop", "api", 3)
	cases := []struct {
		name              string
		started, from, to time.Duration
		want              bool
	}{
		{"runs long now", 2 * time.Minute, 9 * time.Minute,
			8*time.Minute + 30*time.Second, true},
		{"last run was long", 9 * time.Minute, 9 * time.Minute,
			3 * time.Minute, true},
		{"stale run, short kills", 10 * time.Minute, 50 * time.Second,
			5 * time.Second, false},
	}
	for i, tc := range cases {
		id := containerOf(pods[i])
		f.observe(id, map[string]inventory.Value{
			kube.AttrLivenessDelay:    inventory.Number(0),
			kube.AttrLivenessPeriod:   inventory.Number(10),
			kube.AttrLivenessFailures: inventory.Number(3),
			kube.AttrState:            inventory.Text("running"),
			kube.AttrStartedAt:        inventory.Time(f.now.Add(-tc.started)),
			kube.AttrLastStarted:      inventory.Time(f.now.Add(-tc.from)),
			kube.AttrLastFinished:     inventory.Time(f.now.Add(-tc.to)),
		})
		if got := newView(f.snapshot()).ranPastLiveness(id); got != tc.want {
			t.Errorf("%s: ran past liveness = %v, want %v", tc.name, got,
				tc.want)
		}
	}
}
