package dashboard

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// asked is one question with what it is about.
type asked struct {
	ctx  context.Context
	s    *Server
	v    *incident.View
	now  time.Time
	zone *time.Location
	// text is in lower case, the subject's name written as "it".
	text    string
	subject askSubject
	period  question.Period
}

// clockNow is a time that is not asked about: when the person writes ("it's
// 3am and I got paged"), or a number that is no time ("about 3 restarts").
var clockNow = regexp.MustCompile(`(?i)\bit(?:'?s| is) \d{1,2}(?::\d\d)? ?` +
	`(?:am|pm)\b|\babout \d+ (?:restarts?|pods?|replicas?|errors?|alerts?|` +
	`nodes?|containers?|problems?|issues?)\b`)

// answer is the one answer to text: facts kwatch holds, in its words.
func (s *Server) answer(
	ctx context.Context, v *incident.View, reader Questions,
	text string, zone *time.Location,
) AskResponse {
	now := s.now.Now()
	names := s.askNames(v.Incidents())
	subject, spoken := names.subjectOf(text, reader.Known)
	period := question.ReadPeriod(clockNow.ReplaceAllString(text, " "),
		now, zone)
	kind := reader.Kind(reader.Clean(spoken, names.kindOfWord(subject)))
	q := asked{ctx: ctx, s: s, v: v, now: now, zone: zone,
		text: subject.nameless(text), subject: subject, period: period}
	if kind.Also == "" && kind.Name != "problems" && q.alsoBroken() {
		kind.Also = "problems"
	}
	list := names.listed(spoken)
	if len(list) > 0 {
		// One fact for each workload, not two for the first.
		kind.Also = ""
	}
	out := AskResponse{Kind: kind.Name, Period: period.Name,
		Sure: kind.Lead >= sureLead, Links: []AskLink{}}
	// ruled is an answer that does not rest on the model's reading.
	ruled := false
	switch {
	case secretValue.MatchString(strings.ToLower(text)) &&
		!secretPlace.MatchString(strings.ToLower(text)):
		out.Sure, out.Kind = true, "other"
		out.facts = []string{"other"}
		out.Answer = "kwatch never reads the value of a secret."
		ruled = true
	case len(subject.choices) > 0:
		out.Sure = false
		out.Answer = "Do you mean " + eitherOf(subject.choices) + "?"
		ruled = true
	case q.explains(&out), q.scanned(&out),
		!ownTopic(kind) && q.ownLicense(&out):
		ruled = true
	case !s.stillReading() && kind.Name == "fix" &&
		q.fixFirst(list, &out):
	case !s.stillReading() && len(list) == 0 && subject.unknown == "" &&
		(!q.asksTwo() || q.tellsThenAsks()) && q.byTopic(kind, &out):
	case !s.stillReading() && q.agreed(kind, &out,
		func(try *AskResponse) bool {
			return q.aboutNodes(try) || q.aboutCluster(try)
		}):
		out.Sure = true
	case subject.unknown != "" && subject.name == "" &&
		!q.plainWord(reader) && !tellsTheRest[kind.Name]:
		out.Answer = "kwatch finds no workload, service or namespace " +
			"named " + subject.unknown + "."
	case s.stillReading():
		out.Answer = "kwatch is still reading the cluster, so it can't " +
			"say yet."
	case q.halves(text, func(half string) (
		askSubject, string, question.Kind,
	) {
		of, spoken := names.subjectOf(half, reader.Known)
		if of.name == "" && of.namespace == "" {
			of = subject
		}
		return of, spoken, reader.Kind(reader.Clean(spoken,
			names.kindOfWord(of)))
	}, &out):
		out.Sure = true
		if kind.Topic == "" {
			q.topicFact(&out)
		}
	default:
		q.tell(spoken, kind, &out)
		q.eachNamed(list, spoken, kind, &out)
		if kind.Topic == "" {
			q.topicFact(&out)
		}
	}
	if !q.bareName(spoken) {
		q.offerRest(kind, &out)
	}
	if !ruled && !s.stillReading() && len(list) == 0 &&
		subject.unknown == "" && !q.bareName(spoken) &&
		(!q.asksTwo() || q.tellsThenAsks()) {
		q.orAsk(kind, &out)
	}
	q.nameIt(&out)
	if kind.FactNear >= factNear && len(subject.choices) == 0 &&
		!s.stillReading() {
		out.More = moreFacts[kind.Fact]
	}
	if subject.unknown != "" && subject.name == "" && out.Sure &&
		len(out.facts) > 0 && out.facts[0] != "other" {
		out.Answer = "kwatch finds no workload, service or namespace " +
			"named " + subject.unknown + ". In the whole cluster: " +
			out.Answer
	}
	return out
}

// tellsTheRest are the kinds still answered when the question names
// something kwatch does not have: what is wrong and what is used in the
// whole cluster may explain it, and "other" is about no object at all. The
// state, log or repair of an unknown name can only be its own.
var tellsTheRest = map[string]bool{"problems": true, "metrics": true,
	"other": true}

// plainWord reports that the name kwatch does not know is an everyday
// word: "the database" may be any workload, so the question still stands.
func (q asked) plainWord(reader Questions) bool {
	return !strings.Contains(q.subject.unknown, "-") &&
		reader.Known(q.subject.unknown)
}

// plainLead is the lead from which the other readings are not offered beside
// the answer.
const plainLead = .7

// tell answers one question: a rule when its words are plain, else the
// kind the model read.
func (q asked) tell(spoken string, kind question.Kind, out *AskResponse) {
	switch {
	case !q.bareName(spoken) && q.byTopic(kind, out):
	case q.bareName(spoken):
		out.Sure, out.Kind = true, "problems"
		q.reply(out.Kind, out)
	case (kind.Name == "problems" || kind.Name == "fix") &&
		q.causeAndRepair(out):
		out.Sure = true
	case q.agreed(kind, out, func(try *AskResponse) bool {
		return q.byRule(spoken, try)
	}), q.agreed(kind, out, func(try *AskResponse) bool {
		return q.figures(kind, try)
	}):
		out.Sure = true
	case out.Sure && kind.Also != "" && q.asksTwo():
		q.both(kind, out)
	case !out.Sure && kind.Name == "other" && q.outside() != "":
		out.Sure = true
		q.reply("other", out)
	case !out.Sure && (kind.Name == "fix" || kind.Name == "other") &&
		q.subject.name != "" && q.orders() && q.byRule(spoken, out):
		// An order has one answer, whichever of the two it reads as.
		out.Sure = true
	case !out.Sure && kind.Next == "":
		q.clarify(kind, out)
	case kind.Also == "changes" && kind.Name == "state" && !q.holdsState():
		// Which version is out, with no workload named: the last release.
		q.both(kind, out)
	case kind.Lead < plainLead && kind.Next != "":
		q.withOthers(kind, out)
	default:
		q.reply(kind.Name, out)
	}
}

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

// agreed keeps a rule's answer only when it tells the fact the model read.
// Rules know wordings, the model knows meaning: where they differed on new
// questions the model was right nine times in ten.
func (q asked) agreed(
	kind question.Kind, out *AskResponse, rule func(*AskResponse) bool,
) bool {
	try := *out
	if !rule(&try) {
		return false
	}
	if try.alike != "" && try.alike == kind.Name {
		// The same answer serves both readings.
		try.facts = []string{kind.Name}
	}
	if kind.Name != "" && len(try.facts) > 0 &&
		(!slices.Contains(try.facts, kind.Name) ||
			len(try.facts) > 1 && !q.asksTwo()) {
		return false
	}
	*out = try
	return true
}

// nameIt says which name a mistyped one was read as.
func (q asked) nameIt(out *AskResponse) {
	if q.subject.corrected && !strings.Contains(out.Answer,
		cmp.Or(q.subject.name, q.subject.namespace)) {
		out.Answer = "For " + q.subject.label() + ": " + out.Answer
	}
}

func eitherOf(names []string) string {
	names = names[:min(len(names), 3)]
	return strings.Join(names[:len(names)-1], ", ") + " or " +
		names[len(names)-1]
}

func (s *Server) stillReading() bool {
	report, ok := s.selfReport()
	return ok && report.Startup != nil && !report.Startup.Done
}

func (q asked) reply(kind string, out *AskResponse) {
	out.facts = append(out.facts, kind)
	var about []incident.Incident
	switch kind {
	case "problems":
		out.Answer, about = q.problems()
		if len(about) == 0 && q.subject.name != "" &&
			guardWords.MatchString(q.text) {
			out.Answer = strings.TrimSpace(out.Answer + " " + q.allSettings())
		}
	case "changes":
		out.Answer, about = q.changes()
	case "impact":
		out.Answer, about = q.impact()
	case "fix":
		about = q.fixNamed(out)
	case "logs":
		about = q.logs(out)
	case "state":
		out.Answer = q.state()
	case "metrics":
		out.Answer, about = q.metrics()
	default:
		out.Answer = cmp.Or(q.outside(), q.beyond())
	}
	q.link(out, about)
}

func (q asked) link(out *AskResponse, about []incident.Incident) {
	for _, p := range about[:min(len(about), 3)] {
		title, _ := shortText(titleFor(p, q.s.texts.redact), maxInsightText)
		out.Links = append(out.Links, AskLink{ID: p.ID, Title: title})
	}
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
			out.Choices = append(out.Choices, AskChoice{name,
				askPhrases[name]})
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

// open are the subject's issues happening now, most urgent first.
func (q asked) open() []incident.Incident {
	var out []incident.Incident
	for _, p := range q.v.Incidents() {
		if activeIssue(p) && q.subject.about(p) {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, lookFirst)
	return q.ofNamedKind(out)
}

// recorded are all the subject's issues, newest first, within the period
// when it has dates.
func (q asked) recorded() []incident.Incident {
	var out []incident.Incident
	for _, p := range q.v.Incidents() {
		if !q.subject.about(p) {
			continue
		}
		if q.period.Kind == question.PeriodDated &&
			(!p.Opened.Before(q.period.To) ||
				(!p.Resolved.IsZero() && p.Resolved.Before(q.period.From))) {
			continue
		}
		out = append(out, p)
	}
	slices.SortStableFunc(out, func(a, b incident.Incident) int {
		return cmp.Or(b.Opened.Compare(a.Opened), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (q asked) problems() (string, []incident.Incident) {
	open := q.open()
	switch {
	case q.period.Kind == question.PeriodDated:
		return q.inPeriod()
	case len(open) == 1:
		return q.describe(open[0]), open
	case len(open) > 1:
		return q.listOpen(open), open
	case guardWords.MatchString(q.text) && q.sinceWhen() &&
		q.allSettings() != "":
		// Since when it runs is told by reply.
		return "", nil
	case q.period.Kind == question.PeriodPast || q.sinceWhen():
		return q.latest()
	}
	return q.healthy(), nil
}

func (q asked) sinceWhen() bool {
	return strings.Contains(q.text, "since when") ||
		strings.Contains(q.text, "how long") ||
		strings.Contains(q.text, "when did")
}

func (q asked) healthy() string {
	if q.subject.whole() {
		return "The cluster is healthy."
	}
	label := q.subject.label()
	if q.subject.name == "" {
		label = upperFirst(label)
	}
	return label + " is healthy."
}

// describe is one issue: its title, cause and one start time.
func (q asked) describe(p incident.Incident) string {
	title := q.localTimes(sentence(titleFor(p, q.s.texts.redact)))
	why := "Cause unknown."
	if toldFix(p) != "" {
		// The title says what is wrong and kwatch knows what to change.
		why = ""
	}
	if told := q.toldWhy(p, title); told != "" {
		why = told
	} else if d := q.s.detailOf(q.v, p); d.Summary != nil &&
		d.Summary.Why.Text != "" {
		why = sentence(d.Summary.Why.Text)
		if d.Summary.Why.Confidence != "high" {
			why = strings.TrimPrefix(why, "Likely cause: ")
			why = strings.TrimPrefix(why, "Likely: ")
			// This text says there is no cause to name.
			if strings.HasPrefix(why, noOutsideCause) {
				why = noOutsideCause + "."
			} else {
				why = "Likely cause: " + why
			}
		}
	}
	start := p.Onset()
	if start.IsZero() {
		start = p.Opened
	}
	verb := "Started "
	if q.seenOnly(start) {
		verb = "Seen since "
	}
	at := verb + q.when(start)
	if older := q.olderCrash(p); older != "" {
		verb = "First seen "
		at = verb + q.when(p.Opened) + ", " + older
	}
	if verb == "Started " && strings.Contains(why, "It started ") {
		why = strings.Replace(why, "It started ",
			"It started at "+q.when(start)+", ", 1)
		at = ""
	}
	return strings.Join(strings.Fields(title+" "+why+" "+
		ending(p, start, at)), " ")
}

// ending closes a description with the start, when the cause did not
// say it, and how the issue stands.
func ending(p incident.Incident, start time.Time, at string) string {
	state := ""
	switch {
	case !p.Resolved.IsZero():
		state = "resolved after " +
			words(max(p.Resolved.Sub(start), time.Minute))
	case p.State == incident.Recovering:
		state = "recovering now"
	}
	switch {
	case at == "" && state == "":
		return ""
	case at == "":
		return upperFirst(state) + "."
	case state == "":
		return at + "."
	}
	return at + ", " + state + "."
}

// brief is an issue in one clause of a list.
func (q asked) brief(p incident.Incident) string {
	title, _ := shortText(titleFor(p, q.s.texts.redact), 90)
	state := q.sinceWords(p)
	if !p.Resolved.IsZero() {
		state = q.when(p.Opened) + ", resolved"
	}
	return strings.TrimSuffix(title, ".") + " (" + state + ")"
}

func (q asked) list(items []incident.Incident) string {
	var out []string
	for _, p := range items[:min(len(items), 3)] {
		out = append(out, q.brief(p))
	}
	text := strings.Join(out, "; ")
	if more := len(items) - 3; more > 0 {
		text += "; and " + plural(more, "more")
	}
	return text + "."
}

func (q asked) listOpen(open []incident.Incident) string {
	on := ""
	if !q.subject.whole() {
		on = " for " + q.subject.label()
	}
	return plural(len(open), "problems are open") + on + ": " + q.list(open)
}

// latest is the newest recorded issue, when nothing is open.
func (q asked) latest() (string, []incident.Incident) {
	all := q.recorded()
	if len(all) == 0 {
		return "kwatch holds no issue for " + q.subject.label() +
				". It keeps resolved issues for 7 days." + q.watched(time.Time{}),
			nil
	}
	return "Nothing is open now. The latest: " + q.describe(all[0]), all[:1]
}

// stillOpen follows an empty period: a time in the question may only tell
// when the person writes, and what is broken now must not stay hidden.
func (q asked) stillOpen() string {
	open := q.open()
	switch len(open) {
	case 0:
		return ""
	case 1:
		return " Open now: " + q.list(open)
	}
	return " Now " + q.listOpen(open)
}

// inPeriod is the issues that were open during the period.
func (q asked) inPeriod() (string, []incident.Incident) {
	name := periodWords(q.period, q.zone)
	from := q.now.Add(-incident.DefaultRemember)
	if q.period.To.Before(from) {
		return "kwatch keeps 7 days of issues, so it has nothing for " +
			name + ".", nil
	}
	found := q.recorded()
	note := q.watched(q.period.From)
	if note == "" && q.period.From.Before(from) {
		note = " kwatch keeps only 7 days of issues."
	}
	switch len(found) {
	case 0:
		return "kwatch holds no issue for " + q.subject.label() + " " +
			name + "." + note + q.stillOpen(), q.open()
	case 1:
		return q.describe(found[0]) + note, found
	}
	return plural(len(found), "issues") + " " + name + ": " +
		q.list(found) + note, found
}
