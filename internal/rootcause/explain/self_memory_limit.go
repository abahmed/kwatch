package explain

import (
	"fmt"
	"math"

	"github.com/abahmed/kwatch/internal/detection/judge"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// memoryLimitRow is the row that blames a container's own memory limit.
const memoryLimitRow = "memory-limit-too-low"

// scoreLimitHit supports a memory limit that is too low with the use
// kwatch read: a run of the container reached LimitHitShare of the
// limit. An OOM kill with a short run says the limit was hit; this
// says what the container needed.
func scoreLimitHit(v *view, c *candidate) outcome {
	pct, ok := v.limitHitPercent(c)
	if !ok {
		return outcome{}
	}
	return outcome{weight: LimitHitWeight, code: rootcause.ProofLimitHit,
		count: pct, text: fmt.Sprintf(
			"its memory use reached %d%% of the limit", pct)}
}

// limitHitPercent is the highest share of its memory limit, in whole
// percent, that a container of a memory-limit candidate used, when it
// is at least LimitHitShare.
func (v *view) limitHitPercent(c *candidate) (int, bool) {
	best := 0.0
	for _, id := range v.limitContainers(c) {
		container, ok := v.s.Model.Entity(id)
		limit, hasLimit := judge.MemoryLimit(container)
		if !ok || !hasLimit {
			continue
		}
		for _, name := range []string{kube.AttrMemoryPrevPeak,
			kube.AttrMemoryPeak24h} {
			if peak, ok := attrNumber(container, name); ok {
				best = max(best, peak/limit)
			}
		}
	}
	if best < LimitHitShare {
		return 0, false
	}
	return min(100, int(math.Floor(best*100))), true
}

// limitContainers are the containers behind the effects a candidate
// reaches through the memory-limit row.
func (v *view) limitContainers(c *candidate) []inventory.EntityID {
	var out []inventory.EntityID
	for _, effect := range c.direct() {
		if c.covers[effect].match.row.Name != memoryLimitRow {
			continue
		}
		if effect.Kind == kube.KindContainer {
			out = append(out, effect)
			continue
		}
		out = append(out, v.s.Model.Related(effect, inventory.PartOf,
			inventory.Incoming)...)
	}
	return out
}

// capUnprovenLimit keeps a memory limit blamed on the OOM kill alone
// below High: with no reading of use near the limit and no other
// supporting evidence, the row only says the container was killed
// soon after it started.
func (v *view) capUnprovenLimit(
	c *candidate, contributions []Contribution, total float64,
) float64 {
	if len(v.limitContainers(c)) == 0 {
		return total
	}
	for _, o := range contributions {
		if o.Weight > 0 {
			return total
		}
	}
	return min(total, MemoryLimitUnprovenMaxConfidence)
}
