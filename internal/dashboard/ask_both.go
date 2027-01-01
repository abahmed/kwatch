package dashboard

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

// twoAsked is a second question joined to the first, or two facts named
// side by side.
var twoAsked = regexp.MustCompile(`\?.*\w.*\?|(?:\band|\bplus|&|,) ` +
	`(?:also )?(?:is|are|was|were|when|what|who|which|why|how|does|do|` +
	`did|has|have|whether|if|tell|show)\b|` +
	`\b(?:status|state|health|logs?|changes?|cpu|memory|usage|problems?|` +
	`errors?|version|impact) (?:and|&|plus) (?:the )?(?:recent )?` +
	`(?:status|state|health|logs?|changes?|cpu|memory|usage|problems?|` +
	`errors?|version|impact)\b`)

// asksTwo reports a question that asks for two facts itself. Telling two
// for a clear question about one would show it was not understood.
func (q asked) asksTwo() bool { return twoAsked.MatchString(q.text) }

// tellsThenAsks reports a message whose first part only says what happens,
// as in "DNS is failing, tell me the cause": one question, about all of it.
func (q asked) tellsThenAsks() bool {
	at := halfStart.FindStringIndex(q.text)
	return at == nil || !firstAsks.MatchString(strings.ToLower(
		strings.TrimSpace(q.text[:at[0]])))
}

// halfStart is where the second question of a message begins.
var halfStart = regexp.MustCompile(`(?i)(?:\?|,? (?:and|plus|&)) ` +
	`(?:(?:also|then|please|can you|tell me|tell|show me|i need) )*` +
	`(?:is|are|was|were|when|what|who|which|why|how|does|do|did|has|` +
	`have|whether|if|show|status|logs?|changes?|problems?|errors?|` +
	`recent|version|impact)\b`)

// firstAsks tells a first half that asks from one that only sets the
// scene, as in "web is down, and who is affected".
var firstAsks = regexp.MustCompile(`^(?:(?:hey|hi|hello|please|can you|` +
	`could you|i need|i want|tell me|show me|give me|check|show|tell|` +
	`give|list|the|current|recent) )*(?:is|are|was|were|when|what|who|` +
	`which|why|how|does|do|did|has|have|any|it|logs?|errors?|status|` +
	`state|health|memory|cpu|usage|changes?|versions?|problems?)\b`)

// statement is a first half that says how the workload is.
var statement = regexp.MustCompile(`^(?:the )?it (?:is|was|went|has|keeps|` +
	`has been|pod|pods|down|broken)\b`)

// factPair is two facts named side by side, each maybe of its own
// workload: "web status and api replicas".
var factPair = regexp.MustCompile(`^(?:\S+ ){0,6}?(?:\S+ )?` + factNoun +
	`(?: (?:of|for) \S+)? (?:and|plus|&) (?:also )?(?:the )?(?:\S+ )?` +
	factNoun + `(?: (?:of|for) \S+)?(?: please)?[?.! ]*$`)

const factNoun = `(?:status|health|memory|cpu|uptime|version|image|` +
	`replicas?|restarts?|restart count|logs?|nodes?|errors?|changes?)`

var bareFact = regexp.MustCompile(`^(?:the )?` + factNoun +
	`(?: please)?[?.! ]*$`)

var joins = regexp.MustCompile(`(?i) (?:and|plus|&) `)

// joinedBy is what ties the second question to the first.
var joinedBy = regexp.MustCompile(`(?i)^[?.!,& ]+(?:(?:and|plus|also) )*`)

// halves answers a message that holds two questions with the fact of
// each; it reports whether it did. One unclear half leaves it undone.
func (q asked) halves(
	text string, read func(string) (askSubject, string, question.Kind),
	out *AskResponse,
) bool {
	cut := halfStart.FindStringIndex(text)
	facts := factPair.MatchString(strings.ToLower(text))
	if facts {
		cut = joins.FindStringIndex(text)
	}
	if cut == nil || cut[0] == 0 || !facts && !q.asksTwo() {
		return false
	}
	lead := q.subject.nameless(text[:cut[0]])
	if !facts && (!firstAsks.MatchString(lead) ||
		statement.MatchString(lead)) {
		return false
	}
	var told [2]AskResponse
	for i, half := range []string{text[:cut[0]], text[cut[0]:]} {
		half = joinedBy.ReplaceAllString(half, "")
		one := q
		if facts && q.subject.name != "" &&
			bareFact.MatchString(strings.ToLower(half)) {
			// "web memory and restarts": the name serves both.
			half = q.subject.name + " " + half
		}
		of, spoken, kind := read(half)
		one.subject, one.text = of, of.nameless(half)
		if len(strings.Fields(half)) < 2 || kind.Lead < sureLead &&
			!one.plainHalf(spoken) {
			return false
		}
		told[i] = AskResponse{Links: []AskLink{}, Kind: kind.Name,
			Sure: kind.Lead >= sureLead}
		one.tell(spoken, kind, &told[i])
		if !told[i].Sure || len(told[i].facts) != 1 ||
			told[i].facts[0] == "other" {
			return false
		}
	}
	first, second := told[0], told[1]
	if first.facts[0] == second.facts[0] {
		return false
	}
	*out = joined(first, second)
	return true
}

// joined is the answers of two halves as one.
func joined(first, second AskResponse) AskResponse {
	if len(first.Lines) > 0 {
		// Lines follow the text, so the half that has them comes last.
		first, second = second, first
	}
	out := first
	out.Answer = closed(first.Answer) + " " + second.Answer
	out.facts = append(out.facts, second.facts...)
	if len(out.Lines) == 0 {
		out.Lines = second.Lines
	}
	if out.Command == "" {
		out.Command = second.Command
	}
	if len(out.Links) == 0 {
		out.Links = second.Links
	}
	return out
}

// plainHalf reports a half a rule reads without the model.
func (q asked) plainHalf(half string) bool {
	return q.byRule(half, &AskResponse{})
}

// brokenToo is a second question about how things are.
var brokenToo = regexp.MustCompile(`(?:\band|,) (?:is|are|does|do|has|have|` +
	`whether|if) (?:it|they|any|there)\b.*\b(?:errors?|suffering|broken|` +
	`fail\w*|healthy|ok|okay|problems?|issues?|down|up|working)\b|` +
	`\b(?:is )?it (?:ok|okay|up|down|healthy|working|status) and ` +
	`(?:also )?(?:who|what|when|which|how)\b`)

// alsoBroken reports a question that ends by asking whether it is well.
func (q asked) alsoBroken() bool { return brokenToo.MatchString(q.text) }

// both is one answer to a question that touches two close facts: the
// first leads, the second follows in a sentence when kwatch holds it.
func (q asked) both(kind question.Kind, out *AskResponse) {
	if kind.Name == "state" && !q.holdsState() {
		// Without a workload there is no state to tell, only the rest.
		out.Kind = kind.Also
		q.reply(kind.Also, out)
		return
	}
	q.reply(kind.Name, out)
	if !q.subject.whole() {
		out.facts = append(out.facts, kind.Also)
	}
	text, about := q.second(kind)
	_, said, _ := strings.Cut(text, ": ")
	if text == "" || strings.Contains(out.Answer, text) ||
		(kind.Also == "logs" && strings.Contains(out.Answer, said)) {
		// The first fact may already quote the line.
		return
	}
	if _, line, ok := strings.Cut(out.Answer, ": "); ok &&
		kind.Name == "logs" && len(out.Lines) == 0 &&
		strings.Contains(text, line) {
		// The problem quotes the same line.
		out.Answer = text
		return
	}
	if kind.Name == "logs" && len(out.Lines) > 0 {
		// The answer introduces the lines below it, so it comes last.
		out.Answer = text + " " + out.Answer
	} else {
		out.Answer = closed(out.Answer) + " " + text
	}
	if len(out.Links) == 0 {
		q.link(out, about)
	}
}

// closed ends a text that is a raw log line like a sentence.
func closed(text string) string {
	if strings.HasSuffix(text, ".") || strings.HasSuffix(text, ")") {
		return text
	}
	return text + "."
}

// second is the fact that follows; empty when kwatch has nothing to add.
func (q asked) second(kind question.Kind) (string, []incident.Incident) {
	if q.subject.whole() {
		// What is most urgent in the cluster is not about this question.
		return "", nil
	}
	switch kind.Also {
	case "problems":
		return q.wrongNow()
	case "state":
		if q.holdsState() {
			return q.state(), nil
		}
	case "changes":
		if text, about := q.changes(); q.holdsChange() {
			return text, about
		}
	case "impact":
		if _, _, ok := q.target(); ok {
			return q.impact()
		}
	case "logs":
		if _, about, ok := q.target(); ok &&
			q.capturedLine(about[0]) != "" {
			return q.capturedLine(about[0]), about
		}
	case "metrics":
		if rows := q.containers(nil); q.subject.name != "" &&
			len(rows) > 0 {
			reading, _ := q.metrics()
			return reading, nil
		}
	}
	return "", nil
}

// holdsState reports whether the inventory knows the named workload.
func (q asked) holdsState() bool {
	m := q.s.sources.model.Load()
	if m == nil || q.subject.name == "" {
		return false
	}
	for _, id := range q.subject.ids {
		if workloadState(*m, id) != "" {
			return true
		}
	}
	return false
}

// holdsChange reports a release or a change of the subject.
func (q asked) holdsChange() bool {
	book, ok := q.s.releaseBookSnapshot()
	return ok && (len(q.releases(book)) > 0 || q.lastChange() != "")
}
