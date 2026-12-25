package scenarios

import "testing"

// groupedStorms are shared outages read through an error signature that
// names a Service. With the Services unreadable the signature may not be
// stated as the cause, but the storm stays one incident. The callee's own
// failure cannot be tied to it without the Service, so it keeps one
// incident of its own: one more than when every kind is readable, not one
// per workload.
var groupedStorms = []string{"shared-egress-proxy-down",
	"shared-postgres-down-three-namespaces", "dependency-clusterip-dial"}

func TestHiddenServicesKeepAStormGrouped(t *testing.T) {
	t.Parallel()
	for _, s := range restoreScenarios(t) {
		if !contains(groupedStorms, s.name) {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			log, e, base := replayScenario(t, s.dir, s.name)
			checked := 0
			for _, d := range degradationsOf(log, e, base) {
				if d.family != "forbidden-service" {
					continue
				}
				got, err := runDegraded(d)
				if err != nil {
					t.Fatal(err)
				}
				checked++
				if len(got.Incidents) > len(base.Incidents)+1 ||
					len(got.Messages) > len(base.Messages)+1 {
					t.Errorf("incidents %d -> %d, messages %d -> %d",
						len(base.Incidents), len(got.Incidents),
						len(base.Messages), len(got.Messages))
				}
			}
			if checked == 0 {
				t.Fatal("no forbidden-service variant")
			}
		})
	}
}

func contains(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}
