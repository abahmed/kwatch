package observe

import "time"

// Shape names how a series moved.
type Shape string

const (
	// ShapeFlat: the series stayed within a tenth of its peak.
	ShapeFlat Shape = "flat"
	// ShapeJump: one step made most of the rise.
	ShapeJump Shape = "jump"
	// ShapeClimb: the series rose through most steps.
	ShapeClimb Shape = "climb"
	// ShapeVaried: none of the above.
	ShapeVaried Shape = "varied"
)

// Summary is what a series did, in a few numbers.
type Summary struct {
	First, Last, Min, Peak float64
	PeakAt                 time.Time
	LastAt                 time.Time
	Shape                  Shape
	// JumpAt and JumpBy describe the largest single step up, set for
	// ShapeJump.
	JumpAt time.Time
	JumpBy float64
}

// Thresholds of the shape rules, as fractions.
const (
	flatBand     = 0.10
	jumpShare    = 0.50
	jumpMinPeak  = 0.20
	climbRise    = 0.20
	climbSteps   = 3
	minShapeSize = 3
)

// Summarize reduces points, oldest first, to a Summary. ok is false for
// fewer than two points.
func Summarize(points []Point) (s Summary, ok bool) {
	if len(points) < 2 {
		return s, false
	}
	s = Summary{First: points[0].Value, Last: points[len(points)-1].Value,
		LastAt: points[len(points)-1].At, Min: points[0].Value}
	rises, falls := 0, 0
	var jump float64
	for i, p := range points {
		s.Min = min(s.Min, p.Value)
		if p.Value >= s.Peak || i == 0 {
			s.Peak, s.PeakAt = p.Value, p.At
		}
		if i == 0 {
			continue
		}
		step := p.Value - points[i-1].Value
		switch {
		case step > 0:
			rises++
		case step < 0:
			falls++
		}
		if step > jump {
			jump, s.JumpAt = step, p.At
		}
	}
	s.Shape = shapeOf(s, len(points), rises, falls, jump)
	if s.Shape == ShapeJump {
		s.JumpBy = jump
	} else {
		s.JumpAt = time.Time{}
	}
	return s, true
}

// shapeOf applies the rules in order: flat, jump, climb, else varied.
func shapeOf(
	s Summary, n, rises, falls int, jump float64,
) Shape {
	rise := s.Peak - s.First
	switch {
	case s.Peak <= 0 || s.Peak-s.Min <= flatBand*s.Peak:
		return ShapeFlat
	case n >= minShapeSize && jump >= jumpShare*rise &&
		jump >= jumpMinPeak*s.Peak && fallsRarely(n, falls):
		return ShapeJump
	case rises >= climbSteps*falls && rise >= climbRise*s.Peak:
		return ShapeClimb
	}
	return ShapeVaried
}

// fallsRarely reports a series that fell in at most a quarter of its
// steps, so a sawtooth is not read as one jump.
func fallsRarely(n, falls int) bool { return falls*4 <= n-1 }
