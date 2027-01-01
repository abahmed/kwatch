package explain

import (
	"sort"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// Contribution is one scorer's contribution to a cause. Weight is
// signed: positive supports the cause, negative contradicts it. Code and
// the numbers say what the scorer found; Text says it in words for the
// trace. Writers read the code, never the text.
type Contribution struct {
	Scorer string
	Code   rootcause.ProofCode
	// Count and Total are the numbers Code counts (see rootcause.Proof).
	Count, Total int
	// Fields are the field paths of a rootcause.ProofChanged change.
	Fields []string
	// Edits are the values a rootcause.ProofNewRevisionFails revision
	// changed, likeliest culprit first. Count is the revision number.
	Edits  []inventory.FieldChange
	Weight float64
	Text   string
}

// outcome is what a scorer found. A zero outcome says nothing. A veto
// rejects the candidate outright, with the veto as the reason.
type outcome struct {
	weight float64
	code   rootcause.ProofCode
	// count, total and fields are the data of the code.
	count, total int
	fields       []string
	edits        []inventory.FieldChange
	text         string
	veto         string
	// capped marks a cause read from one log line by the log reader:
	// it is worded as likely, never as certain (scorer_logline.go).
	capped bool
	// unseen marks a veto that says what lies behind the candidate
	// happened before kwatch began watching, not that the candidate is
	// wrong: its failures still count as explained from upstream.
	unseen bool
}

// said reports whether the scorer found anything.
func (o outcome) said() bool { return o.text != "" || o.veto != "" }

// scorer reads the view and one candidate and returns its evidence.
type scorer struct {
	name  string
	score func(v *view, c *candidate) outcome
}

// scorers run in this order; the order only affects the trace.
var scorers = []scorer{
	{"temporal", scoreTemporal},
	{"coverage", scoreCoverage},
	{"self-quoted", scoreSelfQuoted},
	{"exclusivity", scoreExclusivity},
	{"specificity", scoreSpecificity},
	{"change", scoreChange},
	{"blast-overlap", scoreBlastOverlap},
	{"outcome", scoreOutcome},
	{"revision", scoreRevision},
	{"shared", scoreShared},
	{"pull-split", scorePullSplit},
	{"co-onset", scoreCoOnset},
	{"limit-hit", scoreLimitHit},
	{"baseline", scoreBaseline},
	{"quality", scoreQuality},
}

func init() {
	// The counterfactual checks come last: they compare with healthy
	// twins and only break ties the other evidence leaves open.
	scorers = append(scorers, counterfactualScorers...)
}

// scored is a candidate with its confidence and evidence.
type scored struct {
	c *candidate
	// raw is the unclamped sum; it ranks candidates whose confidence
	// is capped at 1 alike.
	raw           float64
	confidence    float64
	contributions []Contribution
	veto          string
	// unseen is the veto's outcome.unseen.
	unseen bool
}

// score runs every scorer on a candidate. The prior is the mean of the
// rows that link it to its effects, lowered for long chains.
func (v *view) score(c *candidate) scored {
	out := scored{c: c}
	total := priorOf(c, v.s.Ablation)
	lift := 0.0
	for _, s := range scorers {
		if v.s.Ablation.skips(s.name) {
			continue
		}
		o := v.s.Ablation.without(s.score(v, c))
		if !o.said() {
			continue
		}
		o.weight = v.s.Ablation.shaken(s.name, o.weight)
		if o.veto != "" && out.veto == "" {
			out.veto, out.unseen = o.veto, o.unseen
		}
		total += o.weight
		lift += liftOf(o)
		out.contributions = append(out.contributions, Contribution{
			Scorer: s.name, Code: o.code, Count: o.count, Total: o.total,
			Fields: o.fields, Edits: o.edits, Weight: o.weight,
			Text: firstNonEmpty(o.text, o.veto),
		})
	}
	total = capCorrelated(&out, total)
	sort.SliceStable(out.contributions, func(i, j int) bool {
		return abs(out.contributions[i].Weight) >
			abs(out.contributions[j].Weight)
	})
	if sharedFactorOnly(c) && !c.split {
		total = min(total, sharedFactorCap(out.contributions))
	}
	if dependencyLogOnly(c) {
		total = min(total, DependencyLogMaxConfidence)
	}
	if ownLogOnly(c) {
		total = min(total, OwnLogMaxConfidence)
	}
	if v.changeOnlyDependency(c, out.contributions) {
		total = min(total, ChangeOnlyMaxConfidence)
	}
	total = v.capHidden(c, out.contributions, total)
	if v.releaseUnclaimed(c) {
		total = min(total, ReleaseUnclaimedMaxConfidence)
	}
	total = v.capUnprovenLimit(c, out.contributions, total)
	total = capLikely(total, lift)
	out.raw = total
	out.confidence = min(max(total, 0), 1)
	return out
}

// capHidden caps the score of a candidate that is blind to a cause it
// hides.
func (v *view) capHidden(
	c *candidate, contributions []Contribution, total float64,
) float64 {
	blind := v.blindToHiddenCause(c, contributions) ||
		v.blindToHiddenDNSConfig(c) || v.blindToHiddenCalls(c) ||
		v.blindToUnreadCall(c, contributions)
	if v.blindToHiddenUpstream(c, contributions, total) {
		blind = true
	}
	if blind {
		return min(total, HiddenCauseMaxConfidence)
	}
	return total
}

// liftOf is what a cause read from a log line adds to a score.
func liftOf(o outcome) float64 {
	if o.capped && o.weight > 0 {
		return o.weight
	}
	return 0
}

// capLikely keeps the lift of a cause read from a log line below High:
// the score is at most RivalCap, and never less than it was without
// the line, so reading a line never lowers a cause the other scorers
// already ranked and never changes which root is named.
func capLikely(total, lift float64) float64 {
	if lift == 0 {
		return total
	}
	return min(total, max(total-lift, rootcause.RivalCap))
}

// sharedFactorOnly reports a candidate covering its effects only as
// what they have in common (ModeSharedFactor), with no finding or
// change of its own to blame.
func sharedFactorOnly(c *candidate) bool {
	shared := false
	for _, how := range c.covers {
		if how.derived || how.match.row.Name == selfRow.Name {
			continue
		}
		if how.match.causeMode != ModeSharedFactor {
			return false
		}
		shared = true
	}
	return shared
}

// priorOf averages the priors of the rows that cover other entities,
// and the candidate's own failure when a self row (its own change) says
// why. A candidate covering only itself keeps the self prior.
func priorOf(c *candidate, a Ablation) float64 {
	sum, n := 0.0, 0
	for _, effect := range c.direct() {
		how := c.covers[effect]
		if effect == c.id && how.match.row.Name == selfRow.Name {
			continue
		}
		sum += a.shaken(how.match.row.Name, how.match.row.Prior) *
			decay(len(how.chain)-1, effect)
		n++
	}
	if n == 0 {
		return c.selfPrior()
	}
	return sum / float64(n)
}

// decay lowers a prior by HopDecay for every link past the first. The
// hop from a pod to its container does not count.
func decay(links int, effect inventory.EntityID) float64 {
	if effect.Kind == "container" {
		links--
	}
	factor := 1.0
	for i := 1; i < links; i++ {
		factor *= HopDecay
	}
	return factor
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

// earliestSince is the earliest start of the unhealthy findings of
// ids. ok is false when none has a start time.
func (v *view) earliestSince(ids []inventory.EntityID) (t timeValue) {
	for _, id := range ids {
		for _, f := range v.s.Findings[id] {
			if unhealthy(f) && !f.Since.IsZero() {
				t = t.earlier(f.Since)
			}
		}
	}
	return t
}

// hasUnknown reports whether id has a finding of Unknown health.
func (v *view) hasUnknown(id inventory.EntityID) bool {
	for _, f := range v.s.Findings[id] {
		if f.Health == detection.Unknown {
			return true
		}
	}
	return false
}

// correlatedScorers are the scorers that all read one fact: something
// changed or began before the failures. Their rewards stack without
// being independent, so together they count at most CorrelatedCap.
var correlatedScorers = map[string]bool{
	"temporal": true, "change": true, "outcome": true,
}

// capCorrelated lowers the total by what the correlated rewards exceed
// CorrelatedCap and says so in the trace.
func capCorrelated(out *scored, total float64) float64 {
	sum := 0.0
	for _, c := range out.contributions {
		if correlatedScorers[c.Scorer] && c.Weight > 0 {
			sum += c.Weight
		}
	}
	if sum <= CorrelatedCap+1e-9 {
		return total
	}
	excess := sum - CorrelatedCap
	out.contributions = append(out.contributions, Contribution{
		Scorer: "correlated", Code: rootcause.ProofCorrelated,
		Weight: -excess,
		Text: "timing, change and outcome evidence is one fact; " +
			"only part of it counts"})
	return total - excess
}
