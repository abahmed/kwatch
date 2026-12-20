package observe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func pointsOf(values ...float64) []Point {
	var out []Point
	for i, v := range values {
		out = append(out, Point{
			At: t0.Add(time.Duration(i) * time.Minute), Value: v})
	}
	return out
}

func TestSummarizeShapes(t *testing.T) {
	tests := []struct {
		name   string
		values []float64
		shape  Shape
		peak   float64
	}{
		{"flat", []float64{100, 102, 99, 101, 100}, ShapeFlat, 102},
		{"steady climb", []float64{100, 150, 200, 260, 320, 380, 440, 500},
			ShapeClimb, 500},
		{"sudden jump", []float64{100, 101, 100, 102, 480, 490}, ShapeJump,
			490},
		{"up and down", []float64{100, 400, 120, 380, 110, 390},
			ShapeVaried, 400},
		{"all zero", []float64{0, 0, 0}, ShapeFlat, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, ok := Summarize(pointsOf(tt.values...))
			assert.True(t, ok)
			assert.Equal(t, tt.shape, s.Shape)
			assert.Equal(t, tt.peak, s.Peak)
			assert.Equal(t, tt.values[0], s.First)
		})
	}
}

func TestSummarizeJumpSaysWhenAndHowMuch(t *testing.T) {
	s, _ := Summarize(pointsOf(100, 101, 100, 102, 480, 490))
	assert.Equal(t, t0.Add(4*time.Minute), s.JumpAt)
	assert.Equal(t, 378.0, s.JumpBy)
}

func TestSummarizeNeedsTwoPoints(t *testing.T) {
	_, ok := Summarize(pointsOf(1))
	assert.False(t, ok)
}
