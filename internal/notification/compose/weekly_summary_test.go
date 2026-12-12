package compose

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

func weeklyWriter() Writer {
	w := NewWriter("prod-eu", nil)
	w.Dashboard = func() string { return "https://kwatch.example.com" }
	return w
}

func TestWeeklySummaryEmptyWeekSendsNothing(t *testing.T) {
	// An incident that opened before the window and is still open, with
	// nothing new, makes no message: its own reminders cover it.
	old := openIncident("db", "db, CrashLoopBackOff",
		weeklyNow.Add(-20*24*time.Hour))
	for name, incidents := range map[string][]incident.Incident{
		"no incidents":      nil,
		"still open, quiet": {old},
	} {
		t.Run(name, func(t *testing.T) {
			if _, ok := weeklyWriter().WeeklySummary(
				weeklyInput(incidents)); ok {
				t.Fatal("an empty week produced a message")
			}
		})
	}
}

func TestWeeklySummaryIgnoresWhatNobodyWasToldAbout(t *testing.T) {
	blip := incident.Incident{
		ID: "inc-blip", Root: root("blip"), State: incident.Resolved,
		Opened: dec(3, 1, 0), Resolved: dec(3, 1, 1),
		History: []incident.Occurrence{{Opened: dec(4, 1, 0),
			Resolved: dec(4, 1, 1)}},
	}
	if _, ok := weeklyWriter().WeeklySummary(
		weeklyInput([]incident.Incident{blip})); ok {
		t.Fatal("a silent blip made a summary")
	}
}

func TestWeeklySummaryCountsAndBlocks(t *testing.T) {
	msg, ok := weeklyWriter().WeeklySummary(weeklyInput(busyWeek()))
	if !ok {
		t.Fatal("no summary for a busy week")
	}
	for _, want := range []string{
		"kwatch, prod-eu, Mon 1 Dec to Mon 8 Dec",
		"9 incidents opened, 7 resolved.",
		"checkout, OOMKilled at the 256Mi limit: 4 times. " +
			"Fixed by raising the limit (3), recovered without change (1).",
		"ingest, readiness probe failing after rollout: 2 times. " +
			"Rolled back (2).",
		"payments, ImagePullBackOff, 2d 4h, resolved Thu 09:12 UTC.",
		"Open now (2)",
		"api, FailedScheduling, since Sat 14:03 UTC",
		"Open dashboard: https://kwatch.example.com/issues",
	} {
		if !strings.Contains(msg.Note, want) {
			t.Errorf("note lacks %q:\n%s", want, msg.Note)
		}
	}
	if !msg.IsWeeklySummary() || !msg.IsSummary() ||
		!msg.IsInformational() || msg.Target != "slack" {
		t.Errorf("not a targeted summary kind: %+v", msg)
	}
	if msg.Marker != "" || msg.Status != 0 || msg.DedupKey != "" ||
		msg.PagingOnly || msg.RaisesPage || msg.PageKeyed {
		t.Errorf("a summary must carry no marker, page or key: %+v", msg)
	}
}

func TestWeeklySummaryStaysWithinTwelveLines(t *testing.T) {
	incidents := busyWeek()
	for i := 0; i < 9; i++ {
		name := string(rune('a' + i))
		incidents = append(incidents, openIncident(name,
			name+", Pending", dec(6, 1+i, 0)))
	}
	w := weeklyWriter()
	msg, _ := w.WeeklySummary(weeklyInput(incidents))
	var lines int
	for _, line := range strings.Split(msg.Note, "\n") {
		if line != "" {
			lines++
		}
	}
	if lines > weeklyMaxLines {
		t.Fatalf("%d lines:\n%s", lines, msg.Note)
	}
	if !strings.Contains(msg.Note, "more") {
		t.Errorf("cut items are not counted:\n%s", msg.Note)
	}
}

func TestWeeklySummaryFirstWeekStatesTheRealSpan(t *testing.T) {
	in := weeklyInput(busyWeek())
	in.Since = dec(3, 11, 20)
	msg, _ := weeklyWriter().WeeklySummary(in)
	if !strings.HasPrefix(msg.Note,
		"kwatch, prod-eu, since Wed 3 Dec 11:20 UTC\n") {
		t.Errorf("lead does not state the span:\n%s", msg.Note)
	}
}

func TestWeeklySummaryNamesTheGapsOverAnHour(t *testing.T) {
	in := weeklyInput(busyWeek())
	in.Gaps = []WeeklyGap{
		{From: dec(2, 2, 0), To: dec(2, 2, 20)},
		{From: dec(3, 2, 0), To: dec(3, 4, 20)},
	}
	msg, _ := weeklyWriter().WeeklySummary(in)
	if !strings.Contains(msg.Note,
		"kwatch was not running Wed 02:00 to Wed 04:20 UTC.") {
		t.Errorf("gap line missing:\n%s", msg.Note)
	}
	if strings.Contains(msg.Note, "02:20") {
		t.Errorf("a gap under an hour was said:\n%s", msg.Note)
	}
}

func TestWeeklySummaryWithoutDashboardHasNoLink(t *testing.T) {
	w := NewWriter("prod-eu", nil)
	msg, _ := w.WeeklySummary(weeklyInput(busyWeek()))
	if strings.Contains(msg.Note, "http") ||
		strings.Contains(msg.Note, "Open dashboard") {
		t.Errorf("a link without a dashboard:\n%s", msg.Note)
	}
}

func TestWeeklySummaryNeverForecastsOrScores(t *testing.T) {
	msg, _ := weeklyWriter().WeeklySummary(weeklyInput(busyWeek()))
	text := strings.ToLower(msg.Note + msg.Title)
	for _, banned := range []string{"digest", "score", "health", "trend",
		"likely", "next week", "at risk", "uptime", "mttr", "@here",
		"@channel", "smart"} {
		if strings.Contains(text, banned) {
			t.Errorf("summary says %q:\n%s", banned, msg.Note)
		}
	}
}
