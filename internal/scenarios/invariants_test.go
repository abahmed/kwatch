package scenarios

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// The message invariants (research note, Q4) are checked over every
// message a scenario sends. Each one reads the composed message together
// with the decision it was written from, so a claim is compared with the
// incident's own data (cause record, members, tier) and not with other
// text alone. Text rules are the fallback where the message carries no
// structure for the claim.
//
//	I1  no mutually exclusive claims in one message
//	I2  every stated cause is backed by a cause record and evidence
//	I3  nothing failing in the incident is described as fine
//	I4  no prediction words (the scanner of no_prediction_test.go)
//	I5  counts and times in the text match the structured fields
//	I6  no sentence said twice in one message
//
// Violations are bug candidates. Known ones are listed in
// testdata/message-invariants-known.txt (see
// invariants_scenarios_test.go): the list may shrink, never grow.

// invMsg is one delivered message with the decision that produced it.
// A zero Dec (Action 0) means the message names no single incident (a
// startup summary, roll-up or digest), so incident rules skip it.
type invMsg struct {
	Msg notification.Message
	Dec incident.Decision
}

// invViolation is one broken invariant. Rule is the stable name the
// known-violations list keys on; Detail is for the reader.
type invViolation struct {
	Rule   string
	Detail string
}

// invChecks are all invariants, each returning every violation it finds.
var invChecks = []func(invMsg) []invViolation{
	checkContradictions, checkSeverity, checkCauseBacked,
	checkFailingNotFine, checkNoPrediction, checkCountsAndTimes,
	checkRepeatedSentence,
}

// checkInvariants runs every invariant over one message.
func checkInvariants(m invMsg) []invViolation {
	var out []invViolation
	for _, check := range invChecks {
		out = append(out, check(m)...)
	}
	return out
}

func (m invMsg) hasIncident() bool { return m.Dec.Action != 0 }

// own is the message in kwatch's own words: quoted application text
// and code spans are cut, since they are not kwatch's claims.
func (m invMsg) own() string { return ownWords(m.Msg.Note) }

func ownWords(text string) string {
	return quoted.ReplaceAllString(text, " ")
}

// sentences splits kwatch's words into sentences and clauses.
func sentences(text string) []string {
	text = strings.NewReplacer("\n", ". ", "; ", ". ").Replace(text)
	var out []string
	for _, s := range strings.Split(text, ". ") {
		if s = strings.TrimRight(strings.TrimSpace(s), "."); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// failingNames are the entities the incident holds as failing or
// degraded. Advisories are risks, not failures.
func failingNames(in incident.Incident) []string {
	var names []string
	for _, f := range in.Members {
		if f.Advisory || f.Health == detection.Healthy ||
			f.Health == detection.Unknown || f.Health == 0 {
			continue
		}
		if len(f.Entity.Name) >= 2 {
			names = append(names, f.Entity.Name)
		}
	}
	return names
}

// mentions reports whether text names an entity as a whole word: not
// inside a longer name (api-config, shop/api).
func mentions(text, name string) bool {
	re := regexp.MustCompile(
		`(^|[^\w/.-])` + regexp.QuoteMeta(name) + `($|[^\w/-])`)
	return re.MatchString(text)
}

var numberWords = map[string]int{
	"no": 0, "one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12,
}

// number reads a count the way messages write it: digits or a word.
func number(word string) (int, bool) {
	if n, ok := numberWords[strings.ToLower(word)]; ok {
		return n, true
	}
	n := 0
	for _, c := range word {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, word != ""
}

func regexpQuote(s string) string { return regexp.QuoteMeta(s) }

// mentionsWord reports whether text holds word as a whole word.
func mentionsWord(text, word string) bool {
	return regexp.MustCompile(`\b` + regexp.QuoteMeta(word) + `\b`).
		MatchString(text)
}
