package kube

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A cause check is what kwatch looked at once, read-only, because two
// causes explained a failure equally well. Like metric evidence it enters
// the model as a note on the cause it is about: the engine weighs it
// (rootcause/explain/scorer_checked.go) and a recorded log replays it.
const (
	// CauseCheckSource is the source of cause check notes.
	CauseCheckSource = "cause-check"
	// CauseCheckReason is the reason of every cause check note; each
	// kind of check is a topic of its own.
	CauseCheckReason = "CauseCheck"
)

// CauseCheckKind is what was looked at.
type CauseCheckKind string

// Kinds of cause checks.
const (
	// CheckedConnection opened a connection to the cause.
	CheckedConnection CauseCheckKind = "connection"
	// CheckedLogNames looked in the failing pods' whole log for the names
	// of what the cause changed.
	CheckedLogNames CauseCheckKind = "log-names"
	// CheckedOwnLog looked for an error of its own in the cause's log.
	CheckedOwnLog CauseCheckKind = "own-log"
)

// Verdicts of a cause check, the text of its note.
const (
	causeCheckBlames = "blames"
	causeCheckClears = "clears"
)

// CauseCheck is one verdict about one cause.
type CauseCheck struct {
	Kind CauseCheckKind
	// Blames says the check speaks for the cause, else against it. A
	// check that settles nothing is not recorded.
	Blames bool
	At     time.Time
}

// CauseCheckNote is the observation that records check about cause.
func CauseCheckNote(
	cause inventory.EntityID, check CauseCheck,
) inventory.Observation {
	verdict := causeCheckClears
	if check.Blames {
		verdict = causeCheckBlames
	}
	return inventory.Observation{
		Kind: inventory.Noted, Source: CauseCheckSource, At: check.At,
		Entity: cause, Note: inventory.Note{
			At: check.At, FirstSeen: check.At, Source: CauseCheckSource,
			Reason: CauseCheckReason, Topic: string(check.Kind),
			Message: verdict, Count: 1,
		},
	}
}

// CauseChecksOf reads the cause checks among notes; any other note, and a
// verdict it does not know, is skipped.
func CauseChecksOf(notes []inventory.Note) []CauseCheck {
	var out []CauseCheck
	for _, n := range notes {
		if n.Source != CauseCheckSource || n.Reason != CauseCheckReason ||
			(n.Message != causeCheckBlames && n.Message != causeCheckClears) {
			continue
		}
		out = append(out, CauseCheck{Kind: CauseCheckKind(n.Topic),
			Blames: n.Message == causeCheckBlames, At: n.At})
	}
	return out
}
