package dashboard

import (
	"cmp"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

// withOthers tells the likeliest fact, with the other readings one click
// away.
func (q asked) withOthers(kind question.Kind, out *AskResponse) {
	out.Choices = q.otherReadings(kind)
	out.Sure = true
	q.reply(kind.Name, out)
}

func (q asked) otherReadings(kind question.Kind) []AskChoice {
	var asked AskResponse
	q.clarify(kind, &asked)
	return slices.DeleteFunc(asked.Choices, func(c AskChoice) bool {
		return c.Kind == kind.Name
	})
}

// offerRest puts the other readings beside an answer a rule gave while the
// model was not certain: the rule may have followed it into a wrong one.
func (q asked) offerRest(kind question.Kind, out *AskResponse) {
	if out.Sure && len(out.Choices) == 0 && kind.Lead < plainLead &&
		kind.Next != "" && len(out.facts) > 0 &&
		!slices.ContainsFunc(out.facts, func(f string) bool {
			return f != kind.Name
		}) {
		out.Choices = q.otherReadings(kind)
	}
}

func eitherOf(names []string) string {
	names = names[:min(len(names), 3)]
	return strings.Join(names[:len(names)-1], ", ") + " or " +
		names[len(names)-1]
}

var askPhrases = map[string]string{"problems": "what is wrong",
	"changes": "what changed", "impact": "who is affected",
	"fix": "how to fix it", "state": "the current state",
	"logs": "the log lines", "metrics": "the resource use",
	"other": "something else"}

// clarify asks which of the three likeliest facts is meant instead of
// guessing, and offers them to pick from; "something else" comes last.
func (q asked) clarify(kind question.Kind, out *AskResponse) {
	for _, name := range []string{kind.Name, kind.Next, kind.Third,
		"problems", "state", "changes"} {
		if askPhrases[name] != "" && len(out.Choices) < 3 &&
			!slices.ContainsFunc(out.Choices, func(c AskChoice) bool {
				return c.Kind == name
			}) {
			out.Choices = append(out.Choices, AskChoice{Kind: name,
				Text: askPhrases[name]})
		}
	}
	slices.SortStableFunc(out.Choices, func(a, b AskChoice) int {
		return cmp.Compare(strings.Count(a.Kind, "other"),
			strings.Count(b.Kind, "other"))
	})
	of := ""
	if !q.subject.whole() {
		of = " for " + q.subject.label()
	}
	last := " or " + out.Choices[2].Text + of
	if out.Choices[2].Kind == "other" {
		last = of + ", or " + out.Choices[2].Text
	}
	out.Answer = "Do you want " + out.Choices[0].Text + ", " +
		out.Choices[1].Text + last + "?"
}
