package compose

import (
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// ownLogCause reports a cause read from the workload's own log line
// (explain.OwnLogRow).
func ownLogCause(cause *rootcause.CauseRecord) bool {
	return cause != nil && cause.Rule == explain.OwnLogRow
}

// ownLogClassWords say what the log line says is wrong, by the class
// of the line.
var ownLogClassWords = map[string]string{
	string(explain.ModeOwnInvalidSetting): "its configuration is invalid",
	string(explain.ModeOwnPortInUse): "a port it listens on is " +
		"already in use",
	string(explain.ModeOwnSchema): "its database schema does not match " +
		"what the code expects",
}

// ownLogWords is the clause of an own-log cause about its workload:
// "its configuration is invalid (from its log: "…")".
func ownLogWords(cause *rootcause.CauseRecord) string {
	words, ok := ownLogClassWords[string(cause.Mode)]
	if !ok {
		words = "its own setup is wrong"
	}
	if cause.SharedError == "" {
		return words
	}
	return words + " (from its log: " + quoted(cause.SharedError) + ")"
}

// ownLogClassNames name the class of an own-log cause in the sentence
// that tells it: "Likely cause: invalid configuration (log: …)."
var ownLogClassNames = map[string]string{
	string(explain.ModeOwnInvalidSetting): "invalid configuration",
	string(explain.ModeOwnPortInUse):      "a port already in use",
	string(explain.ModeOwnSchema): "a database schema the code " +
		"does not match",
}

// ownLogSentences tell an own-log cause the way a class read from a
// log line is told, with the line it was read from. The cause is
// likely, never certain, so the sentence says so whatever the score.
func ownLogSentences(f caseFacts, said string) []sentence {
	if f.noLogLines {
		return nil
	}
	cause := f.p.Cause
	name, ok := ownLogClassNames[string(cause.Mode)]
	if !ok {
		return nil
	}
	if cause.SharedError != "" {
		said = cause.SharedError
	}
	return []sentence{{part: partCause, weight: 100,
		text: LikelyCausePrefix + name + " (log: " + quoted(said) + ")."}}
}
