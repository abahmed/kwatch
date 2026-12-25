package incident

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// BeforeAfter is one number measured on the version before a release and
// on the version it brought.
type BeforeAfter struct{ Before, After float64 }

// ReleaseNumbers are what the pods of a workload measure since its last
// release beside what they measured before it. They are readings: none
// says the release is the cause.
type ReleaseNumbers struct {
	Since time.Time
	// Memory is the bytes one pod uses, Throttled the percent of CPU
	// periods it is held back in, Errors the error lines it logs a
	// minute. Each is nil unless it rose clearly.
	Memory, Throttled, Errors *BeforeAfter
}

// How much a number must rise to be worth a reader's time. They decide
// what is shown beside a problem, never whether there is one.
const (
	releaseMemoryGrowth  = 1.25
	releaseMemoryStep    = 32 << 20
	releaseThrottledStep = 10
	releaseErrorsGrowth  = 2
	releaseErrorsLeast   = 1
)

// ReleaseNumbersOf reads the numbers of the workload p is rooted at. nil
// when it had no recent release or nothing rose.
func ReleaseNumbersOf(model inventory.Reader, p Incident) *ReleaseNumbers {
	if model == nil {
		return nil
	}
	e, ok := model.Entity(p.Root)
	if !ok {
		return nil
	}
	since, ok := e.Attribute(kube.AttrReleaseSince)
	if !ok {
		return nil
	}
	out := ReleaseNumbers{Since: since.Value.AsTime(),
		Memory: measuredRise(e, kube.AttrReleaseMemoryBefore,
			kube.AttrReleaseMemoryAfter, func(n BeforeAfter) bool {
				return n.After >= n.Before*releaseMemoryGrowth &&
					n.After-n.Before >= releaseMemoryStep
			}),
		Throttled: measuredRise(e, kube.AttrReleaseThrottledBefore,
			kube.AttrReleaseThrottledAfter, func(n BeforeAfter) bool {
				return n.After-n.Before >= releaseThrottledStep
			}),
		Errors: measuredRise(e, kube.AttrReleaseErrorsBefore,
			kube.AttrReleaseErrorsAfter, func(n BeforeAfter) bool {
				return n.After >= releaseErrorsLeast &&
					n.After >= n.Before*releaseErrorsGrowth
			}),
	}
	if out.Memory == nil && out.Throttled == nil && out.Errors == nil {
		return nil
	}
	return &out
}

// measuredRise is the pair of numbers when both are known and it is clear.
func measuredRise(
	e inventory.Entity, before, after string,
	clearly func(BeforeAfter) bool,
) *BeforeAfter {
	was, known := e.Attribute(before)
	is, measured := e.Attribute(after)
	if !known || !measured {
		return nil
	}
	n := BeforeAfter{}
	n.Before, _ = was.Value.AsNumber()
	n.After, _ = is.Value.AsNumber()
	if !clearly(n) {
		return nil
	}
	return &n
}
