package scorecard

// Coverage is the selective-prediction view of the labelled cases that
// name a root: how often the engine answered with a cause, how often it
// hedged between two or said it had not found one, and how accurate the
// answers were. Accuracy alone hides an engine that answers only the
// easy cases.
type Coverage struct {
	// Cases are the cases whose label names a root.
	Cases int
	// Answered stated one cause; Hedged named a rival too; NotFound
	// stated none (no cause, or a candidate it could not confirm).
	Answered, Hedged, NotFound int
	// AnsweredRight are the answered cases whose root was right; Right
	// counts every case whose root was right, stated or not.
	AnsweredRight, Right int
	// Self counts the cases whose root is the failing entity itself
	// (Case.Self): no cause outside it exists to be found. SelfConcrete
	// of them have a message that gives a concrete failure, and
	// StatesState a message that states the object's own failing
	// condition. ClassStated counts the cases whose message states a
	// class-level cause. They are separate lines of the card: none of
	// them is in Answered.
	Self, SelfConcrete, StatesState, ClassStated int
}

// ScoreCoverage counts the cases that expect a root.
func ScoreCoverage(cases []Case) Coverage {
	var c Coverage
	for _, one := range cases {
		if !one.ExpectsRoot {
			continue
		}
		c.Cases++
		if one.Correct {
			c.Right++
		}
		c.countSelf(one)
		switch {
		case one.Hedged:
			c.Hedged++
		case one.Stated():
			c.Answered++
			if one.Correct {
				c.AnsweredRight++
			}
		default:
			c.NotFound++
		}
	}
	return c
}

// countSelf adds the self-rooted and class-level lines of one case.
func (c *Coverage) countSelf(one Case) {
	if one.ClassStated {
		c.ClassStated++
	}
	if !one.Self {
		return
	}
	c.Self++
	if one.Concrete {
		c.SelfConcrete++
	}
	if one.StatesState {
		c.StatesState++
	}
}

// UpstreamCases are the cases whose root is not the failing entity
// itself: an outside cause existed to be found.
func (c Coverage) UpstreamCases() int { return c.Cases - c.Self }

// UpstreamPercent is the share of upstream cases answered with one
// cause: answered / (answered + hedged + upstream cases left unstated).
// The self-rooted cases are left out because they have no cause outside
// themselves to find; they are shown on their own lines.
func (c Coverage) UpstreamPercent() float64 {
	return percent(c.Answered, c.UpstreamCases())
}

// SelfPercent is the share of root cases that are self-rooted.
func (c Coverage) SelfPercent() float64 { return percent(c.Self, c.Cases) }

// CoverageWithClassPercent is CoveragePercent with the class-level
// causes counted as stated, reported beside it and never in its place.
func (c Coverage) CoverageWithClassPercent() float64 {
	return percent(c.Answered+c.ClassStated, c.Cases)
}

// CoveragePercent is the share of cases answered with one cause.
func (c Coverage) CoveragePercent() float64 {
	return percent(c.Answered, c.Cases)
}

// SelectiveAccuracy is the share of answered cases whose root was right.
func (c Coverage) SelectiveAccuracy() float64 {
	return percent(c.AnsweredRight, c.Answered)
}

// AccuracyPercent is the share of all cases whose root was right.
func (c Coverage) AccuracyPercent() float64 {
	return percent(c.Right, c.Cases)
}

// Baseline scores a trivial rule over scenarios that each had one
// expected root: blame the entity with the most failing findings. It
// shows how hard the scenario set is: an engine that barely beats it is
// being tested on easy cases.
type Baseline struct {
	// Scenarios were guessed; Right of them guessed the root. WithRoot
	// are those whose label names an entity (the rule cannot say
	// "unknown"), and RightWithRoot the ones it got right.
	Scenarios, Right, WithRoot, RightWithRoot int
	// EngineRight and EngineStated are the same scenarios' first root
	// as the engine scored it: right, and right with a stated cause.
	EngineRight, EngineStated int
}

// NaiveBlame is the entity with the most failing findings; ties go to
// the name that sorts first, so the guess does not depend on map order.
// Empty when nothing failed.
func NaiveBlame(failing map[string]int) string {
	best, most := "", 0
	for entity, n := range failing {
		if n > most || n == most && n > 0 && entity < best {
			best, most = entity, n
		}
	}
	return best
}

// BaselinePercent is the rule's accuracy over every guessed scenario.
func (b Baseline) BaselinePercent() float64 {
	return percent(b.Right, b.Scenarios)
}

// BaselineWithRootPercent is the rule's accuracy on labels naming a root.
func (b Baseline) BaselineWithRootPercent() float64 {
	return percent(b.RightWithRoot, b.WithRoot)
}

// EnginePercent is the engine's accuracy on the same scenarios.
func (b Baseline) EnginePercent() float64 {
	return percent(b.EngineRight, b.Scenarios)
}

// EngineStatedPercent counts only roots the engine stated a cause for.
func (b Baseline) EngineStatedPercent() float64 {
	return percent(b.EngineStated, b.Scenarios)
}
