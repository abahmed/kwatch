package app

import (
	"fmt"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// newSolver is the root-cause solver of the pipeline. A workload whose
// failures make it panic is reported without a cause; the panic is
// counted and logged here, as the pipeline does for a whole step.
func newSolver() *explain.Solver {
	solver := explain.NewSolver()
	solver.Contained = func(failures []inventory.EntityID, reason any) {
		metrics.DefaultRegistry().IncPanic("incident")
		klog.ErrorS(nil, "root cause panicked on a workload; it is "+
			"reported without a cause", "component", "pipeline",
			"entity", failures[0].String(), "panic", fmt.Sprint(reason))
	}
	return solver
}
