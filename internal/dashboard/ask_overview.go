package dashboard

import (
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

var (
	// causeWords and repairWords in one question want both told.
	causeWords  = question.Words(`\b(?:why|what happened|show me which)\b`)
	repairWords = question.Words(`\b(?:and|then)\b.*\b(?:fix|` +
		`restart|bring|start it|repair|recover)\b`)
)

// causeAndRepair answers "why does it crash, and can you fix it?".
func (q asked) causeAndRepair(out *AskResponse) bool {
	if !causeWords.MatchString(q.text) || !repairWords.MatchString(q.text) {
		return false
	}
	q.reply("problems", out)
	out.Kind = "problems"
	out.facts = append(out.facts, "fix")
	if _, _, ok := q.target(); !ok {
		return true
	}
	cause := out.Answer
	q.fix(out)
	if !strings.Contains(cause, out.Answer) {
		out.Answer = closed(cause) + " " + out.Answer
	} else {
		out.Answer = cause
	}
	return true
}
