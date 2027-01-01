package dashboard

import "github.com/abahmed/kwatch/internal/question"

// clearAsks are wordings no other rule may take: one meaning, one fact.
// The workload's name reads as "it".
var clearAsks = []plainAsk{
	{question.Words(`\bwhat (?:it was|was it|it) (?:sa(?:id|ying)|` +
		`print(?:ed|ing)|wrote|writing|doing)\b`), "logs", true},
	{question.Words(`\b(?:need|want|get) it back\b|\bit needs to be ` +
		`running\b|\bit (?:memory )?leak fix\b`), "fix", true},
	{question.Words(`\bwhich node[?. ]*$|\bwh?at is run+ing in\b`),
		"state", false},
	{question.Words(`\bit (?:replicas?|pods?) (?:got|were|are) ` +
		`(?:all )?(?:updated|scaled)\b|\bis it scaled\b|` +
		`\b(?:apps?|workloads?|services?|pods?)\b.*\bne?xt to it\b|` +
		`\b(?:it|its|the) certificate\b.*\b(?:valid|expires?|match\w*)\b|` +
		`\bwhere (?:does|do) it (?:get|take|read)\b.*\bfrom\b|` +
		`\b(?:latest|current) release of it[?. ]*$`), "state", true},
	{question.Words(`\bhow many times (?:has|was|is) it (?:been )?` +
		`(?:hit|called|requested)\b|\bslow requests\b|\bit running out of ` +
		`(?:room|space)\b|\b(?:share|rate|percent\w*) of failed\b`),
		"metrics", true},
	{question.Words(`^(?:hey |hi )?how (?:do|can) i (?:check|see|get) ` +
		`.*\b(?:cpu|memory|ram) (?:usage|use)\b|^(?:memory|cpu|ram) ` +
		`utili\w+\b|\bspikes? in (?:5xx|4xx|errors?|latency|traffic)\b`),
		"metrics", false},
	{question.Words(`\bwho triggered\b.*\balert\b|\b(?:alerts?|` +
		`unhealthy|broken|failing)\b.*\b(?:since|before|after) the ` +
		`(?:network policy|config\w*|image|settings?) (?:change|update)\b|` +
		`^is (?:something|anything) wrong with\b|\bstill open for it\b|` +
		`\bconfirm it is not (?:failing|broken|down)\b`),
		"problems", true},
	{question.Words(`\bit depends? on it\b|\bfail\w*\b.*` +
		`\bbecause of it\b`), "impact", true},
	{question.Words(`\b(?:run|write) (?:me )?(?:an? )?sql\b|\b(?:build|` +
		`draw|make) (?:me )?an? (?:graph|chart|dashboard|report)\b|` +
		`\b(?:call|phone|email|text) (?:the|my|our) (?:manager|boss|team|` +
		`customers?)\b|\bplain ?text passwords?\b|\bvulnerab\w+\b|` +
		`\bgoing to run out\b`), "other", false},
}

// clearly answers a question whose wording leaves no doubt.
func (q asked) clearly(out *AskResponse) bool {
	for _, ask := range clearAsks {
		if !ask.words.MatchString(q.text) || ask.named &&
			q.subject.name == "" || ask.kind != "logs" && q.asksTwo() ||
			ask.kind == "metrics" && whyHigh.MatchString(q.text) {
			continue
		}
		out.Kind = ask.kind
		q.reply(out.Kind, out)
		return true
	}
	return false
}
