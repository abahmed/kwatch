package dashboard

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// notMeasured are figures people ask for that kwatch does not read.
var notMeasured = regexp.MustCompile(`\b(latency|response times?|` +
	`error rates?|traffic|throughput|rps|qps|p9\d|disk (?:usage|space)|` +
	`ingestion)\b`)

// namesFigure reports a question about a named figure, such as "CPU
// spikes yesterday?".
func (q asked) namesFigure() bool {
	return memoryWords.MatchString(q.text) || cpuWords.MatchString(q.text) ||
		notMeasured.MatchString(q.text)
}

// figures answers a question that names a figure and was read as asking
// for the reading and for what is wrong with it.
func (q asked) figures(kind question.Kind, out *AskResponse) bool {
	joined := func(name string) bool {
		return name == "problems" || name == "metrics"
	}
	if !q.namesFigure() || !joined(kind.Name) || !joined(kind.Also) {
		return false
	}
	switch {
	case q.asksTwo():
		q.both(kind, out)
	case whyHigh.MatchString(q.text):
		// Why a figure is high is what is wrong.
		out.Kind = "problems"
		q.reply(out.Kind, out)
	default:
		out.Kind = "metrics"
		q.reply(out.Kind, out)
	}
	return true
}

// whyHigh asks for the reason of a figure, not for the figure.
var whyHigh = regexp.MustCompile(`\bwhy\b|\bcaus\w+\b|\breason\b|` +
	`\bany (?:ideas?|clues?|correlation)\b|\bgoi?ng? on\b|\bwrong\b|` +
	`\bexplain\w*\b|\bleak\w*\b|\b(?:is|was) (?:that|it) it\b`)

// wrongNow is one sentence on the subject's issues in the period.
func (q asked) wrongNow() (string, []incident.Incident) {
	if q.period.Kind != question.PeriodNow {
		return q.problems()
	}
	open := q.open()
	if len(open) == 0 {
		return "No problem is open for " + q.subject.label() + ".", nil
	}
	title := strings.TrimSuffix(titleFor(open[0], q.s.texts.redact), ".")
	return "Open problem: " + title + "." + q.others(), open[:1]
}

// unmeasured says which figure of the question kwatch does not read.
func (q asked) unmeasured() string {
	name := notMeasured.FindString(q.text)
	if name == "" {
		return ""
	}
	return "kwatch does not measure " + name + "; it reads memory and CPU. "
}
