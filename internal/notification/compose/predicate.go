package compose

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/abahmed/kwatch/internal/inventory"
)

// predicate turns a detector summary into what follows the subject:
// "Node is low on memory" becomes "is low on memory".
func predicate(id inventory.EntityID, summary string) string {
	summary = clauseText(summary)
	for _, prefix := range subjectWords(id) {
		if hasPrefixFold(summary, prefix+" ") {
			summary = summary[len(prefix)+1:]
			summary = withoutOwnName(summary, id)
			break
		}
	}
	summary = namedHelper(id, rewriteSummary(lowerFirst(summary)))
	for _, verb := range subjectlessVerbs {
		if hasPrefixFold(summary, verb) {
			return lowerFirst(summary)
		}
	}
	if strings.TrimSpace(summary) == "" {
		return "is failing"
	}
	return "is failing: " + lowerFirst(summary)
}

// subjectWords are the ways a detector summary may start with its own
// subject: the kind, its plain word, or the singleton's name.
func subjectWords(id inventory.EntityID) []string {
	words := []string{string(id.Kind), kindWord(id.Kind)}
	if name, ok := singletonNames[id]; ok {
		words = append(words, name, strings.TrimPrefix(name, "the "))
	}
	return append(words, extraSubjectWords[id.Kind]...)
}

// extraSubjectWords are other words detectors use for a kind.
var extraSubjectWords = map[inventory.Kind][]string{
	"validatingwebhookconfiguration": {"admission webhook"},
	"mutatingwebhookconfiguration":   {"admission webhook"},
	"resourcequota":                  {"namespace quota"},
	"external-endpoint":              {"endpoint"},
}

// subjectlessVerbs start summaries that leave the subject out
// ("Reports phase Failed", "Has been pending").
var subjectlessVerbs = []string{"reports ", "has ", "is ", "keeps ",
	"cannot ", "can't ", "references ", "routes ", "calls ", "stopped ",
	"was ", "allows ", "uses ", "needs ", "selects ", "does ", "targets ",
	"did ", "refused ", "could ", "rejects "}

func hasPrefixFold(text, prefix string) bool {
	return len(text) >= len(prefix) &&
		strings.EqualFold(text[:len(prefix)], prefix)
}

// summaryRewrite turns detector wording into plain English. Rewrites
// see the summary after its subject was removed.
type summaryRewrite struct {
	match   *regexp.Regexp
	replace string
}

// summaryRewrites are applied in order; the first match wins.
var summaryRewrites = []summaryRewrite{
	{regexp.MustCompile(`^keeps crashing and is restarting with back-off$`),
		"keeps crashing"},
	{regexp.MustCompile(`^(?i:init) container keeps crashing.*$`),
		"has an init container that keeps crashing"},
	{regexp.MustCompile(`^(?i:sidecar) container keeps crashing.*$`),
		"has a sidecar container that keeps crashing"},
	{regexp.MustCompile(
		`^is killed for exceeding its memory limit and restarting$`),
		"keeps running out of memory"},
	{regexp.MustCompile(`^CPU is throttled (.+) of the time$`),
		"is throttled on CPU $1 of the time"},
	{regexp.MustCompile(`^deletion is blocked by finalizers (.+)$`),
		"is stuck deleting: finalizers $1 hold it"},
	{regexp.MustCompile(`^TLS certificate (.+)$`),
		"has a TLS certificate that $1"},
	{regexp.MustCompile(`^backend (\S+) has no ready pods$`),
		"has no ready pods behind service $1"},
	{regexp.MustCompile(`^0 of (\d+) replicas are ready$`),
		"has no ready replicas (0 of $1)"},
	{regexp.MustCompile(`^(\d+) of (\d+) replicas are ready$`),
		"has only $1 of $2 replicas ready"},
	{regexp.MustCompile(`^cannot be scheduled \(\w+\) for (.+)$`),
		"has waited $1 for a node"},
	{regexp.MustCompile(
		`^(?i:its) controller has not processed the latest change$`),
		"is waiting for its controller to process the latest change"},
	{regexp.MustCompile(
		`^stopped reporting \(kubelet unreachable\) for (.+)$`),
		"has not reported for $1"},
	{regexp.MustCompile(`^is NotReady for (.+)$`),
		"has not been ready for $1"},
	{regexp.MustCompile(`^is NotReady\b(.*)$`), "is not ready$1"},
	{regexp.MustCompile(`^schedule is not a valid cron expression$`),
		"has an invalid schedule"},
	{regexp.MustCompile(`^(?i:kubelet|controller) cannot (.+)$`),
		"cannot $1"},
	{regexp.MustCompile(`^crossed an eviction threshold$`),
		"has crossed its eviction threshold"},
	{regexp.MustCompile(`^selects no pods since its \S+ changed$`),
		"selects no pods"},
	{regexp.MustCompile(
		`^(?:HPA )?\S+ targets (.+), which does not exist\.?$`),
		"targets $1, which does not exist"},
	{regexp.MustCompile(`^kwatch could not reach the kubelet on node \S+ ` +
		`(\d+) times in the last (\d+) hours$`),
		"has a kubelet that kwatch could not reach $1 times in the " +
			"last $2 hours"},
	{regexp.MustCompile(`^last run failed (.+) \(BackoffLimitExceeded\)$`),
		"has a last run that failed $1: it ran out of retries"},
	{regexp.MustCompile(`^last run failed (.+) \(DeadlineExceeded\)$`),
		"has a last run that failed $1: it ran past its time limit"},
	{regexp.MustCompile(`^failed$`), "has failed"},
	{regexp.MustCompile(`^last run failed (.+)$`),
		"has a last run that failed $1"},
	{regexp.MustCompile(`^name does not resolve$`),
		"has a name that does not resolve"},
	{regexp.MustCompile(`^DNS lookup failed$`),
		"has a DNS lookup that failed"},
}

// conditionPattern matches "reports Ready=False (InvalidBrokerConfig)".
var conditionPattern = regexp.MustCompile(
	`^(?i:reports) (\w+)=(False|True)(?: \((\w+)\))?$`)

// conditionWords say what a condition that went wrong means.
var conditionWords = map[string]string{
	"Ready": "is not ready", "Available": "is not available",
	"Accepted": "is not accepted", "Programmed": "is not programmed",
	"Established": "is not established", "ResolvedRefs": "has " +
		"references that do not resolve",
	"Synced": "is not synced", "Reconciled": "is not reconciled",
	"Stalled": "is stalled", "Degraded": "is degraded",
}

func rewriteSummary(summary string) string {
	if m := conditionPattern.FindStringSubmatch(summary); m != nil {
		if words, ok := conditionWords[m[1]]; ok {
			if m[3] != "" {
				words += " (" + splitCamel(m[3]) + ")"
			}
			return words
		}
	}
	for _, r := range summaryRewrites {
		if r.match.MatchString(summary) {
			return plainReason(r.match.ReplaceAllString(summary, r.replace))
		}
	}
	return plainReason(summary)
}

// reasonTail matches a summary that ends in an API reason in brackets:
// "cannot start (RegistryUnavailable)".
var reasonTail = regexp.MustCompile(`^(.*\S) \(([A-Z][a-z]+[A-Z]\w*)\)$`)

// plainReason writes the API reason a summary ends in as words: "cannot
// start (registry unavailable)". A "Failed..." reason only repeats that
// something failed, so it goes: the words before it say what.
func plainReason(summary string) string {
	m := reasonTail.FindStringSubmatch(summary)
	if m == nil {
		return summary
	}
	if strings.HasPrefix(m[2], "Failed") {
		return m[1]
	}
	return m[1] + " (" + splitCamel(m[2]) + ")"
}

// splitCamel writes an API reason as words: "InvalidBrokerConfig"
// becomes "invalid broker config". Runs of capitals stay together, so
// "TLSError" becomes "TLS error".
func splitCamel(text string) string {
	runes := []rune(text)
	var words []string
	start := 0
	for i := 1; i < len(runes); i++ {
		upper := unicode.IsUpper(runes[i])
		nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
		if upper && (unicode.IsLower(runes[i-1]) || nextLower) {
			words = append(words, string(runes[start:i]))
			start = i
		}
	}
	words = append(words, string(runes[start:]))
	for i, word := range words {
		words[i] = lowerFirst(word)
	}
	return strings.Join(words, " ")
}

// clauseText is the first clause of a detector summary with its machine
// durations spoken ("expires in 72h0m0s" reads "expires in three
// days"). What a pod or an event said, between quotes, is never cut or
// rewritten: it is marked as a quotation here and stays byte-exact.
func clauseText(summary string) string {
	summary = firstClause(markDoubleQuotes(summary))
	return outsideQuotes(summary, func(part string) string {
		return wholeNumbers(humanizeText(part))
	})
}

// firstClause drops what follows a semicolon outside quotes; detector
// summaries put commentary there ("low on memory; pods may be evicted").
func firstClause(text string) string {
	before, after, _ := cutOutsideQuotes(text, ";")
	before = strings.TrimSpace(before)
	if stated := factClause(after); stated != "" {
		return before + ", but " + stated
	}
	return before
}

// pluralPredicate turns a predicate about one subject into one about
// several: "has not been ready" becomes "have not been ready", and a
// second verb follows: "is failing: exited with code 1 and is
// restarting" becomes "are failing: … and are restarting", and "since it
// was scheduled" reads "since they were scheduled". Quotations
// and parentheses (which may speak of another subject) keep their verbs.
func pluralPredicate(text string) string {
	first, rest, _ := strings.Cut(text, " ")
	if plural, ok := pluralVerbs[first]; ok {
		first = plural
	}
	depth := 0
	rest = outsideQuotes(" "+rest, func(part string) string {
		part = strings.ReplaceAll(part, " its ", " their ")
		part = strings.ReplaceAll(part, " since it was ",
			" since they were ")
		return pluralSecondVerbs(part, &depth)
	})
	return first + rest
}

// secondVerbs are the verbs a predicate joins with " and ".
var secondVerbs = []string{"is", "has", "keeps"}

// pluralSecondVerbs makes " and is " read " and are " (and so on for
// secondVerbs) outside parentheses. depth carries the parenthesis depth
// from one unquoted part of a predicate to the next.
func pluralSecondVerbs(part string, depth *int) string {
	var b strings.Builder
	for i := 0; i < len(part); {
		switch part[i] {
		case '(':
			*depth++
		case ')':
			*depth = max(*depth-1, 0)
		}
		if *depth == 0 {
			if verb, ok := secondVerbAt(part[i:]); ok {
				b.WriteString(" and " + pluralVerbs[verb] + " ")
				i += len(" and " + verb + " ")
				continue
			}
		}
		b.WriteByte(part[i])
		i++
	}
	return b.String()
}

// secondVerbAt reports the verb of secondVerbs that text starts with,
// after " and ".
func secondVerbAt(text string) (string, bool) {
	rest, ok := strings.CutPrefix(text, " and ")
	if !ok {
		return "", false
	}
	for _, verb := range secondVerbs {
		if strings.HasPrefix(rest, verb+" ") {
			return verb, true
		}
	}
	return "", false
}

var pluralVerbs = map[string]string{
	"is": "are", "has": "have", "keeps": "keep", "reports": "report",
	"was": "were", "references": "reference", "uses": "use",
	"needs": "need", "allows": "allow", "calls": "call", "routes": "route",
	"selects": "select", "runs": "run",
}

// nowState puts "now" into a predicate: "is now not available", "now
// keeps crashing", "now has no ready replicas (0 of 1)". A state that
// says "only" reads badly after "now", so "now has only 1 of 3
// replicas ready" is written "now has 1 of 3 replicas ready". A state
// that counts time puts "now" last: "has not been ready for three
// minutes now", never "now has not been ready". A state that names when
// it began ("since 12:28 UTC") already says it still holds.
func nowState(state string) string {
	if strings.Contains(state, " since ") {
		return state
	}
	if strings.HasPrefix(state, "has been ") ||
		strings.HasPrefix(state, "has not been ") {
		return state + " now"
	}
	if rest, ok := strings.CutPrefix(state, "is "); ok {
		return "is now " + rest
	}
	return "now " + strings.Replace(state, "has only ", "has ", 1)
}
