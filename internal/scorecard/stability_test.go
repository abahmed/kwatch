package scorecard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// told builds a message that stated cause for incident, minutes after t0.
func told(incident, cause string, minutes int, verdict string) Told {
	return Told{
		Incident: incident, Cause: cause,
		At: t0.Add(time.Duration(minutes) * time.Minute), Since: t0,
		Right: verdict == "right", Wrong: verdict == "wrong",
	}
}

func TestRevisionsCountChangesNotRepeats(t *testing.T) {
	s := Story{Told: []Told{
		told("a", "x", 1, ""), told("a", "x", 2, ""), told("a", "y", 3, ""),
		told("a", "x", 4, ""), told("b", "z", 1, ""), told("b", "z", 5, ""),
	}}
	assert.Equal(t, []int{2, 0}, s.Revisions(),
		"x to y to x is two changes; a repeat is none")
	assert.Equal(t, 2, s.MostRevisions())
}

func TestRevisionsAreCountedPerIncident(t *testing.T) {
	s := Story{Told: []Told{
		told("a", "x", 1, ""), told("b", "y", 2, ""),
	}}
	assert.Equal(t, []int{0, 0}, s.Revisions(),
		"two incidents blaming different things revised nothing")
}

func TestMeasureRevisionsMostAndMean(t *testing.T) {
	m := Measure([]Story{
		{Told: []Told{told("a", "x", 1, ""), told("a", "y", 2, "")}},
		{Told: []Told{told("a", "x", 1, ""), told("a", "y", 2, ""),
			told("a", "z", 3, "")}},
		{Told: []Told{told("a", "x", 1, "")}},
		{},
	})
	assert.Equal(t, 3, m.Incidents, "a story that told nothing has none")
	assert.Equal(t, 2, m.MostRevisions)
	assert.InDelta(t, 1.0, m.MeanRevisions, 1e-9)
}

func TestWrongEverSeesAWrongCauseThatWasLaterCorrected(t *testing.T) {
	fixed := Story{Told: []Told{
		told("a", "bad", 1, "wrong"), told("a", "good", 2, "right")}}
	clean := Story{Told: []Told{told("a", "good", 1, "right")}}
	assert.True(t, fixed.WrongEver())
	assert.False(t, clean.WrongEver())
	assert.False(t, Story{Told: []Told{told("a", "owner", 1, "")}}.WrongEver())
	m := Measure([]Story{fixed, clean, fixed})
	assert.Equal(t, 2, m.WrongEver)
}

func TestTimeToCorrectIsFromTheFirstFailureToTheFirstRight(t *testing.T) {
	s := Story{Timed: true, Told: []Told{
		told("a", "bad", 1, "wrong"), told("a", "good", 4, "right"),
		told("a", "good", 9, "right")}}
	d, ok := s.TimeToCorrect()
	assert.True(t, ok)
	assert.Equal(t, 4*time.Minute, d)
	s.Timed = false
	_, ok = s.TimeToCorrect()
	assert.False(t, ok, "an untimed story has no delay")
	_, ok = Story{Timed: true, Told: []Told{
		told("a", "bad", 1, "wrong")}}.TimeToCorrect()
	assert.False(t, ok, "never told a right cause")
}

func TestMeasureTimeToCorrectPercentiles(t *testing.T) {
	var stories []Story
	for i := 1; i <= 20; i++ {
		stories = append(stories, Story{Timed: true, Told: []Told{
			told("a", "good", i, "right")}})
	}
	m := Measure(stories)
	assert.Equal(t, 20, m.Timed)
	assert.Equal(t, 10*time.Minute, m.P50)
	assert.Equal(t, 19*time.Minute, m.P95)
	assert.Zero(t, Measure(nil).P95)
}

func TestWrongBeforeCorrectNeedsAWrongStrictlyEarlier(t *testing.T) {
	before := Story{Told: []Told{
		told("a", "bad", 1, "wrong"), told("a", "good", 2, "right")}}
	after := Story{Told: []Told{
		told("a", "good", 1, "right"), told("a", "bad", 2, "wrong")}}
	together := Story{Told: []Told{
		told("a", "good", 1, "right"), told("b", "bad", 1, "wrong")}}
	never := Story{Told: []Told{told("a", "bad", 1, "wrong")}}
	assert.True(t, before.WrongBeforeCorrect())
	assert.False(t, after.WrongBeforeCorrect(), "wrong came after the right")
	assert.False(t, together.WrongBeforeCorrect(), "same moment is not before")
	assert.False(t, never.WrongBeforeCorrect(), "never right is not a 'before'")
	m := Measure([]Story{before, after, together, never})
	assert.Equal(t, 3, m.Answered)
	assert.Equal(t, 1, m.WrongBefore)
	assert.InDelta(t, 100.0/3, m.WrongBeforePercent(), 1e-9)
}

func TestARightFlagOnAWrongMessageDoesNotCountAsCorrect(t *testing.T) {
	both := Told{Incident: "a", Cause: "x", At: t0, Since: t0,
		Right: true, Wrong: true}
	_, ok := Story{Told: []Told{both}}.firstRight()
	assert.False(t, ok)
}
