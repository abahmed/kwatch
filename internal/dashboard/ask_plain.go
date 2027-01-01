package dashboard

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

// plainAsk is a wording with one meaning and the one fact it asks for.
type plainAsk struct {
	words *regexp.Regexp
	kind  string
	// named is set where the wording needs a workload.
	named bool
}

// plainAsks are read in order; "it" stands for the workload's name.
var plainAsks = []plainAsk{
	// A general question about Kubernetes is not about this cluster.
	{regexp.MustCompile(`^why (?:would|do|does) (?:an? )?(?:pods?|` +
		`containers?|nodes?|deployments?|services?) \w+|` +
		`^(?:can you |could you |please )*write (?:me )?(?:an? )?` +
		`(?:it )?(?:\w+ )?(?:code|script|tests?|config\w*)\b|` +
		`\b(?:legal|lawyer)\b`), "other", false},
	{regexp.MustCompile(`\bdifference between (?:an? )?(?:pods?|deployments?|` +
		`statefulsets?|daemonsets?|jobs?|services?|nodes?)\b|` +
		`\b(?:predict|forecast)\b`), "other", false},
	// The last or next run of a job, not what it wrote.
	{regexp.MustCompile(`\blogs?\b.*\blast run\b`), "logs", true},
	{regexp.MustCompile(`\b(?:last|next) (?:time|tiem|run)\b.*\b(?:ran|` +
		`runs?|cron|job)\b|\b(?:job|cron\w*|backup)\b.*\b(?:last|next) ` +
		`(?:time|run)\b|\b(?:job|cron\w*)\b.*\b(?:ran|runs?) ` +
		`(?:last|next)[?.! ]*$|\bdid (?:the )?it (?:\w+ )?(?:job|cron\w*) ` +
		`run\b`), "state", true},
	// Who will feel it, whenever that is.
	{whoFeels, "impact", true},
	{regexp.MustCompile(`\bmore than one it\b|\b(?:next to|beside|` +
		`alongside) it[?.! ]*$`), "state", true},
	{regexp.MustCompile(`\b(?:warnings?|messages?)\b.*\boutput\b|` +
		`\bdid it (?:print|log|write)\b`), "logs", true},
	// Words about the last reply, praise, and what a term means.
	{regexp.MustCompile(`^(?:good|great|nice|excellent) (?:work|job|one)\b|` +
		`^(?:well done|perfect|awesome)\b|\b(?:exposed|leaked) (?:secrets?|` +
		`tokens?|keys?|credentials?|passwords?)\b`), "other", false},
	{regexp.MustCompile(`\b(?:command|cmd|kubectl|tail)\b.*\blogs?\b|` +
		`^tail\b|\bprevious (?:it )?container\b`), "logs", true},
	// What a program writes, now or before.
	{regexp.MustCompile(`\bw(?:h)?at\b.*\b(?:is|are|was) (?:it )?(?:writ+ing|` +
		`printing|logging|outputting)\b`), "logs", true},
	// Which problem comes first.
	{regexp.MustCompile(`\bto (?:fix|check|look at|handle|solve) first\b|` +
		`\bshould (?:i|we) (?:fix|check|look at|handle|solve) first\b|` +
		`\bhow bad is it\b|\b(?:working|up|ok|okay|healthy|fine|down) ` +
		`or (?:not|no|down|broken)\b|\beverything (?:good|ok|okay|fine)\b|` +
		`\b(?:can'?t|cannot|unable to) (?:sign|log) ?in\b|` +
		`\b(?:slow\w*|lag+\w*)\b.*\b(?:limits?|thr?ott?l\w*)\b|` +
		`\bhalf(?:way)? (?:updated|done|rolled)\b|\b(?:command|cmd) ` +
		`(?:for|to see|to check) it status\b|[?!.] it (?:is )?(?:ok|okay|` +
		`fine|up|healthy)[?! ]*$`), "problems", false},
	{regexp.MustCompile(`\bkilled\b.*\bmemory\b|\boom ?killed\b|` +
		`\bevict(?:ed|ions?)\b|\bleak(?:s|ing)? (?:memory|ram)\b|` +
		`\b(?:memory|ram) leaks?\b`), "problems", false},
	// Is it hit too: how it does, not whom it hits.
	{regexp.MustCompile(`\b(?:is it|it is|it's) (?:also |too )?(?:affected|` +
		`suffering|hit)\b|\bsame (?:symptoms?|problem|issue)\b`),
		"problems", true},
	{regexp.MustCompile(`\b(?:node|noed|machine|host) (?:failure|failed|` +
		`crash\w*|outage)\b.*\b(?:hit|hurt|touch|affect|reach)\b|` +
		`\b(?:hit|hurt|lose|lost|affect\w*)\b.*\b(?:node|noed|machine|` +
		`host) (?:failure|failed|crashed|went)\b`), "impact", true},
	// What a lost node takes along.
	{regexp.MustCompile(`\b(?:node|server|machine|host)\b.*\b(?:leav\w+|` +
		`goes|gone|dies|away)\b|\bpull(?:ing)? (?:the|a|that) (?:node|` +
		`server|machine|host)\b`), "impact", true},
	// The wish to have it back.
	{regexp.MustCompile(`\b(?:need|want|get|make) it (?:back|healthy|` +
		`running|up)\b|\bit (?:back|healthy|running)(?: up| again)? ` +
		`(?:fast|asap|quick\w*|online)\b|\bit back now\b|\bit needs to be (?:back|` +
		`healthy|running|up)\b`), "fix", true},
	{regexp.MustCompile(`\b(?:what|who|which)\b.*\b(?:eating|hogging|` +
		`burning|using up)\b.*` +
		`\b(?:cpu|memory|ram)\b`), "metrics", false},
	{regexp.MustCompile(`\bcron\b.*\bscheduled\b|\bwhen did it last run\b|` +
		`\bvolumes?\b.*\b(?:how big|size)\b|\bhow big\b.*\bvolumes?\b|` +
		`^(?:show me |list )?(?:the )?connections? (?:of|between|from)\b|` +
		`\bsuspended\b|\b(?:how many|percent\w*|share) .*\b(?:pods?|` +
		`replicas?) (?:are|is) ` +
		`(?:ready|up)\b`), "state", true},
	// How a namespace is.
	{regexp.MustCompile(`\bhow(?:'?s| is| are)(?: things in)?(?: the)? ` +
		`(?:it namespace|namespace it)\b|\bnamespace it (?:ok|okay|fine|` +
		`healthy|up)\b|\bit namespace (?:ok|okay|fine|healthy|up)\b|` +
		`\bhappening in\b.*\bnamespace\b`), "problems", false},
	// The command that brings it back.
	{regexp.MustCompile(`\b(?:command|cmd|line)\b.*\b(?:reviv\w*|` +
		`bring\w*|recover\w*|restor\w*|(?:get|put)s? it back)\b`),
		"fix", false},
	{regexp.MustCompile(`\b(?:share|rate|percent\w*|number) of ` +
		`(?:failed|failing)\b|\b(?:failures?|errors?|requests?)\b.*` +
		`\b(?:numbers|in numbers)\b|\bp9\d\b|\bslower than\b|\bhow slow\b|` +
		`\bhow many ` +
		`(?:5xx|4xx|requests|reqs|calls)\b`), "metrics", true},
	{regexp.MustCompile(`\b(?:what|which|any)\b.*\b(?:different|` +
		`differences?|actually changed)\b|\btouched\b|\b(?:deployed|` +
		`released|shipped|rolled out) ` +
		`(?:in|over|during|within) (?:the )?(?:last|past)\b`),
		"changes", false},
	{regexp.MustCompile(`\b(?:people|users?|customers?|clients?|anyone|` +
		`anybody)\b.*\b(?:notic(?:e|ed|es|ing)|actually (?:see|feel))\b`),
		"impact", true},
}

// whoFeels asks whom a failure reaches, now or later.
var whoFeels = regexp.MustCompile(`\b(?:will|would|do|did|can|could) ` +
	`(?:the |our |any )?(?:users?|customers?|clients?|people)\b.*` +
	`\b(?:see|feel|get|lose|face|hit)\b|\bwh?(?:at|ich|o)\b.*` +
	`\b(?:fails?|breaks?|stops?) (?:if|when) it\b|\bit (?:\w+ )?used by[?.! ]*$`)

// meaningWord asks for the sense of a word, whatever else is named.
var meaningWord = regexp.MustCompile(`\bwh?at (?:does|do) (?:that|this|the) ` +
	`(?:word|term) mean\b|\bmeaning of (?:the |that |this )?(?:word|term)\b`)

// outgoing asks for what a workload connects to.
var outgoing = regexp.MustCompile(`\b(?:outgoing|outbound)\b.*` +
	`\b(?:connections?|calls?|traffic|links?)\b`)

// scalerWords ask how a workload scales by itself.
var scalerWords = regexp.MustCompile(`\b(?:hpa|auto ?scaler)\b|` +
	`\b(?:max\w*|min\w*)\b.*\bscale\b`)

// plainly answers a wording that has one meaning; it reports whether it
// did.
func (q asked) plainly(out *AskResponse) bool {
	if whyWords.MatchString(q.text) && !plainAsks[0].words.MatchString(
		q.text) {
		return false
	}
	named := q.subject.name != ""
	if len(strings.Fields(q.text)) < 9 && correction.MatchString(q.text) ||
		meaningWord.MatchString(q.text) || !named && meaning.MatchString(q.text) {
		out.Kind = "other"
		q.reply(out.Kind, out)
		return true
	}
	if named && scalerWords.MatchString(q.text) &&
		!brokenWords.MatchString(q.text) {
		out.Kind = "state"
		q.reply(out.Kind, out)
		return true
	}
	for _, ask := range plainAsks {
		if !ask.words.MatchString(q.text) || ask.named && !named {
			continue
		}
		out.Kind = ask.kind
		if q.asksTwo() && ask.kind != "problems" && q.alsoBroken() {
			q.both(question.Kind{Name: ask.kind, Also: "problems"}, out)
			return true
		}
		q.reply(out.Kind, out)
		return true
	}
	return false
}
