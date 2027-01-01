package explain

import (
	"fmt"
	"math"

	"github.com/abahmed/kwatch/internal/detection/judge"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// memoryLimitRow is the row that blames a container's own memory limit.
const memoryLimitRow = RuleMemoryLimitTooLow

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
		if container, ok := v.s.Model.Entity(id); ok {
			best = max(best, limitShare(container))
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

// limitShare is the highest share of its memory limit kwatch read the
// container use, in its last run or the last day; 0 when unknown.
func limitShare(container inventory.Entity) float64 {
	limit, ok := judge.MemoryLimit(container)
	if !ok || limit <= 0 {
		return 0
	}
	best := 0.0
	for _, name := range []string{kube.AttrMemoryPrevPeak,
		kube.AttrMemoryPeak24h} {
		if peak, ok := attrNumber(container, name); ok {
			best = max(best, peak/limit)
		}
	}
	return best
}

// killedAtLimit reports a container OOM-killed again and again
// (OOMRepeatedKills) whose killed run kwatch read: from its first
// reading at OOMSteadyStartShare of the limit or more up to
// LimitHitShare. It needs the limit on every run, however long the run,
// as a leak does not.
func killedAtLimit(container inventory.Entity) bool {
	limit, ok := judge.MemoryLimit(container)
	restarts, _ := attrNumber(container, kube.AttrRestarts)
	if !ok || limit <= 0 || restarts < OOMRepeatedKills ||
		attrText(container, kube.AttrLastReason) != reasons.OOMKilled {
		return false
	}
	killed, ok1 := attrTime(container, kube.AttrLastFinished)
	ended, ok2 := attrTime(container, kube.AttrMemoryPrevEnded)
	first, _ := attrNumber(container, kube.AttrMemoryPrevStart)
	peak, _ := attrNumber(container, kube.AttrMemoryPrevPeak)
	gap := killed.Sub(ended).Abs()
	return ok1 && ok2 && gap <= OOMRunMatchGap &&
		satAtLimit(first, peak, limit)
}

// satAtLimit reports a run whose first reading was OOMSteadyStartShare of
// the limit or more and whose highest reached LimitHitShare of it.
func satAtLimit(first, peak, limit float64) bool {
	return first >= OOMSteadyStartShare*limit && peak >= LimitHitShare*limit
}
