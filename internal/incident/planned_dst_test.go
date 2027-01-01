package incident

import (
	"testing"
	"time"
)

// A nightly scale-down at 20:00 local time (a downscaler, a cron scaler
// or a CronJob with a time zone) moves by an hour in UTC when daylight
// saving time begins or ends. kwatch compares in UTC and does not know
// the schedule's zone, so it accepts that one move: the runs after the
// change are still the schedule's.
func TestPlannedScheduleSurvivesADaylightSavingChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no zone data")
	}
	cases := map[string][]int{
		// Daylight saving time ends on 25 October 2026.
		"ends": {2026, 10, 22, 23, 24, 25, 26},
		// It begins on 28 March 2027.
		"begins": {2027, 3, 25, 26, 27, 28, 29},
	}
	for name, c := range cases {
		run := func(day int) PlannedOp {
			return PlannedOp{Down: true, At: time.Date(c[0],
				time.Month(c[1]), day, 20, 0, 0, 0, berlin)}
		}
		h := plannedHistory{run(c[2]), run(c[3]), run(c[4])}
		if runs, ok := h.scheduled(run(c[5])); !ok || runs != 3 {
			t.Errorf("%s: first run after the change: runs=%d scheduled=%v",
				name, runs, ok)
		}
		h = append(h, run(c[5]))
		if runs, ok := h.scheduled(run(c[6])); !ok || runs != 3 {
			t.Errorf("%s: second run after the change: runs=%d "+
				"scheduled=%v", name, runs, ok)
		}
	}
}

// The hour a schedule may move does not widen the tolerance: a run an
// hour off on one day does not hide the runs on time before it, and a
// single run an hour off is still no schedule.
func TestPlannedHourMoveIsOneMoveOnly(t *testing.T) {
	op := PlannedOp{Down: true, At: t0}
	day := 24 * time.Hour
	h := plannedHistory{
		{Down: true, At: t0.Add(-3 * day)},
		{Down: true, At: t0.Add(-2 * day)},
		{Down: true, At: t0.Add(-day - time.Hour)},
	}
	if runs, ok := h.scheduled(op); !ok || runs != 2 {
		t.Errorf("an hour off yesterday after two runs on time: "+
			"runs=%d scheduled=%v", runs, ok)
	}
	h = plannedHistory{
		{Down: true, At: t0.Add(-3 * day)},
		{Down: true, At: t0.Add(-2*day - time.Hour)},
		{Down: true, At: t0.Add(-day)},
	}
	if runs, ok := h.scheduled(op); !ok || runs != 2 {
		t.Errorf("an hour off between runs on time: runs=%d scheduled=%v",
			runs, ok)
	}
	h = plannedHistory{{Down: true, At: t0.Add(-day + time.Hour)}}
	if runs, ok := h.scheduled(op); ok || runs != 1 {
		t.Errorf("one run an hour off: runs=%d scheduled=%v", runs, ok)
	}
	h = plannedHistory{
		{Down: true, At: t0.Add(-2*day + 2*time.Hour)},
		{Down: true, At: t0.Add(-day + 2*time.Hour)},
	}
	if runs, ok := h.scheduled(op); ok {
		t.Errorf("two hours off is another schedule: runs=%d", runs)
	}
}

// An incident that opens at 20:00 local time every evening is routine,
// before and after the night daylight saving time ends.
func TestRoutineSurvivesADaylightSavingChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skip("no zone data")
	}
	evening := func(day int) time.Time {
		return time.Date(2026, 10, day, 20, 0, 0, 0, berlin)
	}
	for _, last := range []int{24, 25, 26, 27} {
		p := &Incident{Occurrences: []time.Time{evening(last - 2),
			evening(last - 1), evening(last)}}
		if !routine(p) {
			t.Errorf("evenings up to 10-%d: not routine", last)
		}
	}
	// An hour off is no routine of its own: one evening an hour later
	// between two on time leaves two days, not three.
	p := &Incident{Occurrences: []time.Time{evening(20),
		evening(21).Add(time.Hour), evening(22)}}
	if routine(p) {
		t.Errorf("an hour off between evenings on time made a routine")
	}
}
