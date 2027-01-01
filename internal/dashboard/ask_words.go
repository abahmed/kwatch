package dashboard

import (
	"fmt"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/question"
)

// when is a time as "10:02 today", in the reader's zone.
func (q asked) when(t time.Time) string {
	t, now := t.In(q.zone), q.now.In(q.zone)
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	clock := t.Format("15:04")
	switch day(t) {
	case day(now):
		return clock + " today"
	case day(now.AddDate(0, 0, -1)):
		return clock + " yesterday"
	}
	return clock + " on " + t.Format("Mon 2 Jan")
}

func plural(n int, what string) string {
	return fmt.Sprintf("%d %s", n, what)
}

var periodText = map[string]string{"today": "today",
	"overnight": "overnight", "yesterday": "yesterday",
	"weekend": "at the weekend", "thisweek": "this week",
	"lastweek": "last week", "thismonth": "this month",
	"lastmonth": "last month"}

// periodWords names a dated period in an answer.
func periodWords(p question.Period, zone *time.Location) string {
	if text := periodText[p.Name]; text != "" {
		return text
	}
	if day, ok := strings.CutPrefix(p.Name, "day:"); ok {
		return "on " + upperFirst(day)
	}
	if month, ok := strings.CutPrefix(p.Name, "month:"); ok {
		return "in " + upperFirst(month)
	}
	if p.Name == "clock" {
		return "between " + p.From.In(zone).Format("15:04") + " and " +
			p.To.In(zone).Format("15:04")
	}
	return "in the last " + words(p.To.Sub(p.From))
}
