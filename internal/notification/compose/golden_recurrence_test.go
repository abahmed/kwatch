package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

const day = 24 * 60

// earlier is a told occurrence that resolved daysAgo days before the
// golden start.
func earlier(daysAgo int, fix incident.Fix, what, by string,
) incident.Occurrence {
	return incident.Occurrence{Heard: true,
		Opened:   at(-daysAgo*day-30, 0),
		Resolved: at(-daysAgo*day, 0), Fix: fix, FixWhat: what, FixBy: by}
}

// seenThrice is the rollout incident with three earlier occurrences,
// the latest closed by a rollback two days ago.
func seenThrice(last incident.Occurrence) incident.Incident {
	p := badRollout()
	p.History = []incident.Occurrence{
		earlier(20, incident.FixChange, "", ""),
		earlier(9, incident.FixNone, "", ""), last}
	return p
}

var rolledBack = earlier(2, incident.FixRollback,
	"rollback to revision 13", "alice")

func recurrenceCases() []goldenCase {
	resolved := func(p incident.Incident) incident.Decision {
		p.State, p.Resolved, p.Revision = incident.Resolved, at(9, 30), 3
		return incident.Decision{Action: incident.Resolve, Incident: p,
			Reason: "healthy for 2m"}
	}
	return []goldenCase{
		{"recurrence_pro", func() notification.Message {
			return Writer{}.Write(announce(seenThrice(rolledBack)), at(5, 0))
		}},
		{"recurrence_community", func() notification.Message {
			return Writer{Community: true}.Write(
				announce(seenThrice(rolledBack)), at(5, 0))
		}},
		{"recurrence_count_only", func() notification.Message {
			return Writer{}.Write(announce(seenThrice(
				earlier(2, incident.FixNone, "", ""))), at(5, 0))
		}},
		{"recurrence_resolved", func() notification.Message {
			return Writer{}.Write(resolved(seenThrice(rolledBack)),
				at(11, 30))
		}},
	}
}

func TestRecurrenceLineAbsentOnFirstTimeAndInsideRepeatRun(t *testing.T) {
	first := Writer{}.Write(announce(badRollout()), at(5, 0))
	run := seenThrice(rolledBack)
	run.RepeatCount = 2
	again := Writer{}.Write(announce(run), at(5, 0))
	for name, m := range map[string]notification.Message{
		"first": first, "repeat run": again} {
		if strings.Contains(m.Note, "Seen ") {
			t.Errorf("%s: unexpected line: %q", name, m.Note)
		}
	}
}

func TestRecurrenceLineIsPastFactsOnly(t *testing.T) {
	m := Writer{}.Write(announce(seenThrice(rolledBack)), at(5, 0))
	for _, banned := range []string{"will ", "likely", "expect",
		"usually", "every "} {
		if strings.Contains(strings.ToLower(m.Note), banned) {
			t.Errorf("forbidden %q in %q", banned, m.Note)
		}
	}
}

func TestRecurrenceUpdateDoesNotRepeatTheLine(t *testing.T) {
	d := announce(seenThrice(rolledBack))
	d.Action = incident.Update
	if m := (Writer{}).Write(d, at(6, 0)); strings.Contains(m.Note, "Seen ") {
		t.Errorf("update repeats the line: %q", m.Note)
	}
}
