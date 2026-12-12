package compose

import (
	"fmt"
	"strings"
	"time"
)

// weeklySection is a labelled run of lines. more counts the items cut to
// keep the message short.
type weeklySection struct {
	label string
	lines []string
	more  int
}

// size is the lines the section takes: label, items and the "+N more".
func (s weeklySection) size() int {
	n := 1 + len(s.lines)
	if s.more > 0 {
		n++
	}
	return n
}

func (s weeklySection) written() []string {
	out := append([]string{s.label}, s.lines...)
	if s.more > 0 {
		out = append(out, fmt.Sprintf("+%d more", s.more))
	}
	return out
}

// stamp writes a time as "Thu 09:12 UTC", the timeline's format.
func stamp(t time.Time) string {
	return t.UTC().Format("Mon 15:04") + " UTC"
}

func dateOf(t time.Time) string { return t.UTC().Format("Mon 2 Jan") }

// span writes a duration as "2d 4h", "5h 10m" or "35m".
func span(d time.Duration) string {
	d = d.Round(time.Minute)
	days := int(d / (24 * time.Hour))
	hours := int(d % (24 * time.Hour) / time.Hour)
	minutes := int(d % time.Hour / time.Minute)
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dm", max(minutes, 1))
}

func plain(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// weeklyHead is the lead line: cluster and window.
func weeklyHead(cluster string, in WeeklyInput) string {
	parts := []string{"kwatch"}
	if cluster != "" {
		parts = append(parts, cluster)
	}
	from := dateOf(in.Now.Add(-WeeklyWindow)) + " to " + dateOf(in.Now)
	if !in.Since.IsZero() && in.Since.After(in.Now.Add(-WeeklyWindow)) {
		from = "since " + in.Since.UTC().Format("Mon 2 Jan 15:04") + " UTC"
	}
	return strings.Join(append(parts, from), ", ")
}

func weeklyCounts(f weeklyFacts) string {
	return plain(f.opened, "incident") + " opened, " +
		fmt.Sprintf("%d resolved.", f.resolved)
}

func repeatedLines(rs []repeatedFact) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		line := fmt.Sprintf("%s: %d times.", r.label, r.count)
		if how := endedSentence(r); how != "" {
			line += " " + how
		}
		out = append(out, line)
	}
	return out
}

// endedSentence lists how the occurrences ended, "Rolled back (2)".
func endedSentence(r repeatedFact) string {
	parts := make([]string, 0, len(r.order))
	for i, how := range r.order {
		n := r.ended[how]
		if i == 0 {
			how = strings.ToUpper(how[:1]) + how[1:]
		}
		parts = append(parts, fmt.Sprintf("%s (%d)", how, n))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ") + "."
}

func longestLine(l longestFact) string {
	end := "open since " + stamp(l.since)
	if !l.resolved.IsZero() {
		end = "resolved " + stamp(l.resolved)
	}
	return fmt.Sprintf("%s, %s, %s.", l.label, span(l.duration), end)
}

func gapLine(gaps []WeeklyGap) string {
	g := gaps[0]
	line := "kwatch was not running " + g.From.UTC().Format("Mon 15:04") +
		" to " + stamp(g.To) + "."
	if len(gaps) > 1 {
		line = strings.TrimSuffix(line, ".") +
			fmt.Sprintf(" (+%d more).", len(gaps)-1)
	}
	return line
}
