package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// oldOpenWeek is a problem open for three weeks (since Mon 17 Nov
// 09:30) and a blip this week, so the summary is sent.
func oldOpenWeek() []incident.Incident {
	old := openIncident("api", "api, FailedScheduling",
		weeklyNow.Add(-21*24*time.Hour+30*time.Minute))
	blip := incident.Incident{ID: "inc-x", Root: root("x"),
		State: incident.Resolved, Announced: dec(3, 10, 0),
		Opened: dec(3, 10, 0), Resolved: dec(3, 10, 20),
		Problem: "x, CrashLoopBackOff"}
	return []incident.Incident{old, blip}
}

// A problem open for three weeks is listed with its date in a summary
// sent on a Monday at 09:00: "since Mon 09:30 UTC" would read as half
// an hour from now. Times of the last few days keep the short form.
func TestWeeklyStampsOlderTimesWithTheirDate(t *testing.T) {
	msg, ok := weeklyWriter().WeeklySummary(weeklyInput(oldOpenWeek()))
	if !ok {
		t.Fatal("no summary")
	}
	if !strings.Contains(msg.Note,
		"api, FailedScheduling, since Mon 17 Nov 09:30 UTC") {
		t.Errorf("the open problem has no date:\n%s", msg.Note)
	}
	if strings.Contains(msg.Note, "since Mon 09:30 UTC") {
		t.Errorf("an undated stamp three weeks back:\n%s", msg.Note)
	}
	if got := stamp(dec(4, 9, 12), weeklyNow); got != "Thu 09:12 UTC" {
		t.Errorf("a recent time is dated: %q", got)
	}
}

// The problem that stayed open longest is the one open for three weeks,
// even though it opened before the window: Longest lists it.
func TestWeeklyLongestIncludesAProblemStillOpen(t *testing.T) {
	msg, ok := weeklyWriter().WeeklySummary(weeklyInput(oldOpenWeek()))
	if !ok {
		t.Fatal("no summary")
	}
	want := "Longest\napi, FailedScheduling, 20d 23h, open since " +
		"Mon 17 Nov 09:30 UTC."
	if !strings.Contains(msg.Note, want) {
		t.Errorf("Longest leaves out the problem still open:\n%s",
			msg.Note)
	}
}
