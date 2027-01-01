package question

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The rules that name the period of a question. No model is used. Go
// has no lookahead, so those checks are done in code.

var numberWords = map[string]int{"zero": 0, "one": 1, "two": 2,
	"three": 3, "four": 4, "five": 5, "six": 6, "seven": 7, "eight": 8,
	"nine": 9, "ten": 10, "eleven": 11, "twelve": 12, "a": 1, "an": 1,
	"the": 1, "few": 3, "couple": 2, "thirty": 30, "fifteen": 15,
	"twenty": 20, "half": 1, "several": 3}

const (
	dayNames   = `monday|tuesday|wednesday|thursday|friday|saturday|sunday`
	monthNames = `january|february|march|april|june|july|august|` +
		`september|october|november|december`
	amountWords = `zero|one|two|three|four|five|six|seven|eight|nine|` +
		`ten|eleven|twelve|a|an|the|few|couple|thirty|fifteen|twenty|` +
		`half|several`
	units = `minutes?|mins?|m|hours?|hrs?|h|days?|d|weeks?|months?`
)

type periodPattern struct {
	re   *regexp.Regexp
	name string // "day", "month", "n", "clock" or the period itself
}

func pattern(expr, name string) periodPattern {
	return periodPattern{re: regexp.MustCompile(expr), name: name}
}

// The first rule that matches wins, so the order matters.
var periodPatterns = []periodPattern{
	pattern(`\b(?:last |on |since |this )?(`+dayNames+`)s?\b`, "day"),
	pattern(`\b(`+monthNames+`|q[1-4])\b`, "month"),
	pattern(`(?:last|past|previous|in|over|for|within|since|about)?\s*`+
		`(?:the )?(?:last|past|previous)?\s*(\d+|\b(?:`+amountWords+
		`))(?: of)?\s?(?:\+ )?(`+units+`)\b`, "n"),
	pattern(`\b(?:over ?night|last night'?s?|night(?:ly)?|while i `+
		`(?:was )?(?:slept|asleep|sleeping))\b`, "overnight"),
	pattern(`\byesterday'?s?\b`, "yesterday"),
	pattern(`\b(?:week-?end|holidays?|vacation)\b`, "weekend"),
	pattern(`\b(?:last|previous|past) weeks?'?s?\b|\bweek before\b`,
		"lastweek"),
	pattern(`\b(?:this|the|current) week'?s?\b|\bweekly\b|`+
		`\bwhile (?:i was )?(?:out|away|off)\b`, "thisweek"),
	pattern(`\b(?:last|previous|past) months?'?s?\b`, "lastmonth"),
	pattern(`\bthis month'?s?\b|\bmonthly\b|\b(?:this|last) quarter\b`,
		"thismonth"),
	pattern(`\b(?:last|past) (?:hour)\b`, "1h"),
	pattern(`\b(?:today'?s?|this (?:morning|afternoon|evening)|`+
		`(?:since|after) lunch|earlier|this am|tonight|night shift|`+
		`quiet night)\b`, "today"),
	pattern(`\b(?:at|around|since|after|before|about)\s\d{1,2}`+
		`(?::?\d\d)?\s?(?:am|pm)?\b|\b\d{1,2}\s?(?:am|pm)\b|`+
		`\b\d{1,2}:\d\d\b`, "clock"),
}

var (
	// beforeDoing cuts "before I go home": it names no period.
	beforeDoing = regexp.MustCompile(`\bbefore (?:i|we|the|going|` +
		`handover|go|demo|my|you|they|it|he|she|a|our)\b.*`)
	everyTail   = regexp.MustCompile(`\bevery\s*(?:few|\d+)?\s*$`)
	afterAmount = regexp.MustCompile(
		`^ (?:old|window|interval|timeout|from now)`)
	listedMinutes = regexp.MustCompile(`^(?:five|ten|5|10) minutes:`)
	// countedThing is a number that counts things, not a time.
	countedThing = regexp.MustCompile(
		`^\s*(?:pods?|replicas?|percent|%|times|nodes?|mb|gb|mi|gi)`)
	pastWords = regexp.MustCompile(`(?i)\b(?:did|was|were|happened|` +
		`before|previous(?:ly)?|past|last time|last (?:outage|incident|` +
		`crash|failure|restart|error)|last (?:\w+ )?(?:fail|crash|` +
		`restart|go|went|broke)\w*|history|historical|how often|` +
		`how many times|how many (?:incidents|outages|crashes)|` +
		`incidents|outages|downtimes|(?:incident|outage|downtime) ` +
		`(?:\w+ )?(?:date|time|notes|details|report|reports|` +
		`resolution)|last (?:major )?(?:incident|outage)|` +
		`the incident|any downtime|downtime recently|last shift|` +
		`similar problem|when \w+[\w -]* failed|handoff summary|` +
		`recent slo|catch me up|breaches|over the|timeline|` +
		`post ?mortem|recap|recurring|ever|again|came back|come back|` +
		`back again|times has)\b`)
	nowWords = regexp.MustCompile(`\b(?:right now|now|just|currently|` +
		`at the moment|is|are|isnt|isn't|still|why (?:is|are|does|do)|` +
		`keeps?|status|wrong)\b`)
	pastOverNow = regexp.MustCompile(`\b(?:again|the incident|` +
		`any downtime|came back|come back|back again|incidents?|before|` +
		`recently|happened|did|were|was)\b`)
)

// periodName is now, past, <N>h, <N>d, today, overnight, yesterday,
// weekend, thisweek, lastweek, thismonth, lastmonth, day:<weekday>,
// month:<month> or clock. past is over, with no date given.
func periodName(q string) string {
	for _, r := range periodPatterns {
		if name, ok := r.match(q); ok {
			return name
		}
	}
	p, n := pastWords.FindString(q), nowWords.MatchString(q)
	if p != "" && !(n && pastOverNow.MatchString(p)) {
		return periodPast
	}
	return periodNow
}

func (p periodPattern) match(q string) (string, bool) {
	for _, m := range p.re.FindAllStringSubmatchIndex(q, -1) {
		text := q[m[0]:m[1]]
		if (p.name == "n" || p.name == "clock") && repeats(q, m[0], text) {
			return "", false
		}
		switch p.name {
		case "n":
			if name, ok := amount(q, m); ok {
				return name, true
			}
		case "clock":
			if !countedThing.MatchString(q[m[1]:]) {
				return p.name, true
			}
		case "day", "month":
			return p.name + ":" + q[m[2]:m[3]], true
		default:
			return p.name, true
		}
	}
	return "", false
}

// repeats reports "every 5 minutes", which is no period.
func repeats(q string, at int, text string) bool {
	head := q[:at]
	if strings.TrimSpace(text) == "every" {
		head += text
	}
	return everyTail.MatchString(head)
}

// amount reads "3 hours" as 3h and "two weeks" as 14d.
func amount(q string, m []int) (string, bool) {
	if afterAmount.MatchString(q[m[1]:]) || listedMinutes.MatchString(q) {
		return "", false
	}
	text, word, unit := q[m[0]:m[1]], q[m[2]:m[3]], q[m[4]:m[5]]
	n, err := strconv.Atoi(word)
	if err != nil {
		n = numberWords[word]
		if unit == "m" || unit == "h" || unit == "d" {
			return "", false
		}
	}
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "the ") && !strings.Contains(text, "last") &&
		!strings.Contains(text, "past") &&
		!strings.Contains(text, "previous") {
		return "", false
	}
	h := float64(n) * hoursIn(unit)
	if h < 48 {
		return strconv.Itoa(max(1, int(math.Round(h)))) + "h", true
	}
	return strconv.Itoa(int(math.Round(h/24))) + "d", true
}

func hoursIn(unit string) float64 {
	switch {
	case strings.HasPrefix(unit, "mo"):
		return 720
	case unit[0] == 'm':
		return 1.0 / 60
	case unit[0] == 'h':
		return 1
	case unit[0] == 'd':
		return 24
	}
	return 168
}
