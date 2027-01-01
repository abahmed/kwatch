package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A program that ends by itself on a busy node is not the node's
// failure. One that gave up waiting, was killed by the kubelet or was
// asked to stop may be.
func TestABusyNodeDoesNotEndPrograms(t *testing.T) {
	for name, tc := range map[string]struct {
		line     string
		code     float64
		liveness bool
		mode     detection.Mode
		want     bool
	}{
		"unknown name": {"wget: bad address 'db:8080'", 1, false,
			detection.ModePressureStall, false},
		"killed, no reason": {"", 137, false,
			detection.ModePressureStall, false},
		"gave up waiting": {"dial tcp 10.0.0.7:5432: i/o timeout", 1, false,
			detection.ModePressureStall, true},
		"killed by its probe": {"", 137, true,
			detection.ModePressureStall, true},
		"asked to stop": {"", 143, false,
			detection.ModePressureStall, true},
		// A condition needs failures of two workloads on the node
		// (TestNodeConditionNeedsTwoWorkloads): web fails there too.
		"a broken node": {"", 1, false,
			detection.NodeConditionModeOf("KernelDeadlock"), true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			nodes := f.nodes("zone-a", "n1")
			pod := f.workload("shop", "api", 1, nodes...)[0]
			app := containerOf(pod)
			f.fail(nodes[0], tc.mode, degradedH, 1, "")
			f.observe(app, map[string]inventory.Value{
				kube.AttrLastErrorLine: inventory.Text(tc.line),
				kube.AttrLastExitCode:  inventory.Number(tc.code)})
			f.fail(app, detection.ModeCrashLoop, failingH, 3, "")
			if tc.liveness {
				f.fail(app, detection.ModeCrashLoopLiveness, failingH, 3, "")
			}
			if tc.mode != detection.ModePressureStall {
				web := f.workload("shop", "web", 1, nodes...)[0]
				f.fail(containerOf(web), detection.ModeCrashLoop,
					failingH, 3, "")
			}
			if got := nodeCovers(f, nodes[0], app); got != tc.want {
				t.Fatalf("node covers = %v, want %v", got, tc.want)
			}
		})
	}
}
