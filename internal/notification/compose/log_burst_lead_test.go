package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// memoryKill is a container of the burst incident's workload killed at
// its memory limit.
func memoryKill() detection.Finding {
	return detection.Finding{
		Entity: kube.ContainerID("shop", "orders-7d9-abc12", "app"),
		Reason: reasons.OOMKilled, Severity: detection.Critical,
		Since: at(0, 30),
		Summary: "Container is killed for exceeding its memory limit " +
			"and restarting",
	}
}

// TestLogBurstLeadsOnlyAWorkloadThatIsUp checks that "is up but
// failing" leads only while nothing else fails and the cause, if any,
// can explain a burst.
func TestLogBurstLeadsOnlyAWorkloadThatIsUp(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(*incident.Incident)
		leads bool
	}{
		{"burst alone", func(*incident.Incident) {}, true},
		{"burst beside a memory kill", func(p *incident.Incident) {
			kill := memoryKill()
			p.Members[kill.Key()] = kill
		}, false},
		{"cause that explains no burst", func(p *incident.Incident) {
			p.Cause = &rootcause.CauseRecord{Root: p.Root,
				Rule: "memory-limit-too-low", Score: 0.9}
		}, false},
		{"cause that explains any failure", func(p *incident.Incident) {
			p.Cause = &rootcause.CauseRecord{Root: p.Root,
				Rule: explain.RuleOwnChange, Score: 0.9}
		}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := burstIncident(312, 2, 3600)
			tc.edit(&p)
			if got := logBurst(p, sortedMembers(p)) != nil; got != tc.leads {
				t.Fatalf("log burst leads = %v, want %v", got, tc.leads)
			}
			lead := leadText(gatherFacts(announce(p), at(5, 0), nil))
			if up := strings.Contains(lead, "is up but failing"); up !=
				tc.leads {
				t.Fatalf("lead %q: up but failing = %v, want %v",
					lead, up, tc.leads)
			}
		})
	}
}
