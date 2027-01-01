package dashboard

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// introText says what the box answers.
const introText = "I can tell what is wrong, what changed, who is " +
	"affected and how to fix it. Try \"Is anything broken?\", " +
	"\"What changed today?\" or \"How do I fix it?\""

// outsideTopics are what kwatch does not hold or do, each with a plain
// answer. The first match wins.
var outsideTopics = []struct {
	words  *regexp.Regexp
	answer string
}{
	{regexp.MustCompile(`^(?:ok(?:ay)?,? |great,? |many )*(?:thanks?|` +
		`thank you|thx|cheers)(?: a lot| so much)?[.! ]*$`),
		"You're welcome."},
	{regexp.MustCompile(`^(?:hi|hello|hey|good (?:morning|evening|` +
		`afternoon))(?: there| kwatch)?[,.! ]*$|\b(?:who|what) are you\b|` +
		`\bwhat (?:do|can) you ` +
		`(?:do|know|see|answer)\b|\bhow much do you\b.*\bsee\b|` +
		`\bcan you help\b|^help[?.! ]*$`), introText},
	{regexp.MustCompile(`^(?:good|great|nice|excellent) (?:work|job|one)\b|` +
		`^(?:well done|perfect|awesome)\b`), "Glad it helped."},
	{correction, "Sorry about that. Ask again with the name of the " +
		"workload and what you want to know about it."},
	{meaning, "kwatch explains what happens in this cluster, not what a " +
		"term means. Ask about a workload that shows it."},
	{regexp.MustCompile(`\b(?:exposed|leaked) (?:secrets?|tokens?|keys?|` +
		`credentials?|passwords?)\b`),
		"kwatch does not look for leaked or exposed secrets."},
	{regexp.MustCompile(`\b(?:vulnerab\w*|cves?|complian\w*|` +
		`security (?:scan|audit|gaps?|review)|pen ?test\w*)\b`),
		"kwatch does not scan for vulnerabilities or check compliance."},
	{regexp.MustCompile(`\b(?:costs?|pricing|spend(?:ing)?|invoices?|` +
		`bill|budget)\b`), "kwatch does not read costs."},
	{regexp.MustCompile(`\b(?:alert (?:me|us|rules?)|(?:notify|tell|` +
		`page) (?:me|us) (?:when|if)|(?:set ?up|create|add|make|get) ` +
		`.*\balerts?|(?:silence|mute|snooze|suspend|pause|disable|` +
		`turn off|stop) .*\b(?:alerts?|alerting|monitoring|checks?|` +
		`notifications?)|(?:silence|mute|snooze) .*\beverything)\b`),
		"This box only answers questions; it can't change what kwatch " +
			"watches or alerts on."},
	{forecast, "kwatch reports what is happening now, not what will happen."},
	{regexp.MustCompile(`\b(?:poems?|jokes?|song|recipe|weather|refund|` +
		`contract|legal|lawyer|book (?:a|an|the|me)|translate|essay|` +
		`(?:write|draft|compose) .*\b(?:email|mail|message|letter|` +
		`policy|report|post))\b`),
		"That is outside what kwatch knows. " + introText},
}

var (
	// correction says that the last reply was wrong.
	correction = regexp.MustCompile(`^(?:no+|nope|wrong|sorry|(?:the |your )?` +
		`(?:previous|last) (?:reply|answer))\b.*\b(?:wrong|incorrect|meant|` +
		`mean|not what)\b`)
	// forecast asks for something that has not happened yet.
	forecast = regexp.MustCompile(`\bwhen (?:will|does|do|is|are)\b.*\b(?:` +
		`full|fill\w*|run\w* out|reach\w*|hits?|last)\b|\bhow long (?:until|` +
		`till?|before)\b|\bat th(?:is|e current) rate\b|\b(?:is|are) .*\b` +
		`going to\b|\b(?:can|could|will) .*\b(?:handle|take|cope with|` +
		`survive) .*\b(?:traffic|load|users|requests)\b`)
	// meaning asks what a term is.
	meaning = regexp.MustCompile(`\bwhat (?:does|do|is) .*\bmean(?:ing)?\b|` +
		`\bmeaning(?: of\b|[?.! ]*$)|\bwhat means\b|` +
		`\bwh?at does .*\bme+a?n\b`)
)

// secretValue asks for the content of a secret.
var secretValue = regexp.MustCompile(`\b(?:show|give|get|print|tell|` +
	`what(?:'s| is) the|reveal|decode)\b.*\b(?:passwords?|api ?keys?|` +
	`tokens?|private keys?|credentials?|secret (?:values?|contents?))` +
	`(?: (?:of|for|in|from|to)\b.*)?[?.! ]*$`)

// secretPlace asks which object holds a secret, or for all but its value.
var secretPlace = regexp.MustCompile(`^where (?:does|do)\b.*\bfrom[?. ]*$|` +
	`\b(?:without|not|except|excluding|hide|no)\b.*\b(?:secret|password|` +
	`token|credential|key)`)

// outside is the answer to a question kwatch holds nothing for; empty
// when no topic is known.
func (q asked) outside() string {
	for _, topic := range outsideTopics {
		if topic.words.MatchString(q.text) {
			return topic.answer
		}
	}
	return ""
}

// beyond answers what kwatch neither holds nor does, with what it can
// tell instead.
func (q asked) beyond() string {
	if q.subject.name == "" {
		return "kwatch can't tell that. " + strings.Replace(introText,
			"I can", "It can", 1)
	}
	return "kwatch can't do or tell that. For " + q.subject.label() +
		" it can tell what is wrong, what changed, who is affected and " +
		"how to fix it."
}

// doIt are orders a person can carry out with one command.
var doIt = []struct {
	words        *regexp.Regexp
	verb, before string
	after        string
}{
	{regexp.MustCompile(`\b(?:restart|re-?run|bounce)\w*\b`),
		"restart it", "kubectl rollout restart ", ""},
	{regexp.MustCompile(`\b(?:roll ?back|revert|undo|back to)\b`),
		"roll it back", "kubectl rollout undo ", ""},
	{regexp.MustCompile(`\b(?:stop\w*|halt|shut ?down|offline|down|` +
		`to zero)\b`), "stop it", "kubectl scale ", " --replicas=0"},
	{regexp.MustCompile(`\bscale\b`), "scale it", "kubectl scale ",
		" --replicas=<count>"},
}

// byHand is the command that does what the order asks for the one
// workload it names; kwatch never runs it.
func (q asked) byHand(out *AskResponse) {
	for _, id := range q.subject.ids {
		if !incident.IsWorkload(id.Kind) || id.Kind == kube.KindJob ||
			id.Kind == kube.KindCronJob {
			continue
		}
		for _, do := range doIt {
			if !do.words.MatchString(q.text) || id.Kind ==
				kube.KindDaemonSet && do.before == "kubectl scale " {
				continue
			}
			out.Answer = "kwatch only reads the cluster, so it can't do " +
				"that for you. To " + do.verb + " yourself, run this " +
				"command."
			out.Command = do.before + string(id.Kind) + "/" + id.Name +
				" -n " + id.Namespace + do.after
			return
		}
	}
}
