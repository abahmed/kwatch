package compose

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
)

// checkWeeklyGolden compares got with testdata/<name>; -update rewrites it.
func checkWeeklyGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden file; run with -update: %v", err)
	}
	if got != string(want) {
		t.Fatalf("%s changed\n got: %s\nwant: %s", name, got, want)
	}
}

func TestWeeklySummaryGoldenSlack(t *testing.T) {
	msg, _ := weeklyWriter().WeeklySummary(weeklyInput(busyWeek()))
	got := msg.Render(notification.SlackDialect()) + "\n"
	checkWeeklyGolden(t, "weekly_summary_slack.golden", got)
}

func TestWeeklySummaryGoldenPlainText(t *testing.T) {
	msg, _ := weeklyWriter().WeeklySummary(weeklyInput(busyWeek()))
	got := msg.Title + "\n\n" + msg.Note + "\n"
	checkWeeklyGolden(t, "weekly_summary_plain.golden", got)
}

func TestWeeklySummaryGoldenCommunityFirstWeek(t *testing.T) {
	in := weeklyInput(busyWeek())
	in.Since = dec(3, 11, 20)
	msg, _ := NewWriter("", nil).WeeklySummary(in)
	checkWeeklyGolden(t, "weekly_summary_community_first_week.golden",
		msg.Title+"\n\n"+msg.Note+"\n")
}
