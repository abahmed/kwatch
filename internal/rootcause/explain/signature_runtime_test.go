package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// Unrelated workloads that each run out of heap, or crash natively, in
// the same half hour print the runtime's words, the same for any
// program: they are not one shared error.
func TestRuntimeNoticesDoNotGroupWorkloads(t *testing.T) {
	for _, line := range []string{
		"FATAL ERROR: Reached heap limit Allocation failed - JavaScript " +
			"heap out of memory",
		"Exception in thread \"main\" java.lang.OutOfMemoryError: Java " +
			"heap space",
		"fatal error: runtime: out of memory",
		"Segmentation fault (core dumped)",
	} {
		f := newFixture(t)
		var effects []inventory.EntityID
		for _, name := range []string{"orders", "etl", "search"} {
			for _, pod := range f.workload("ns-"+name, name, 1) {
				c := containerOf(pod)
				f.failError(c, detection.ModeCrashLoop, line)
				effects = append(effects, c)
			}
		}
		e := f.explain()
		for _, id := range effects {
			if c, ok := e.CauseOf(id); ok &&
				c.Root.Kind == KindFailureSignature {
				t.Errorf("%q: %s blamed on the shared error", line, id)
			}
		}
	}
}
