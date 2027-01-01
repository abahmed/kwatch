package dashboard

import (
	"cmp"
	"fmt"
	"regexp"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Plain wordings with one meaning, whatever the model makes of them.
var (
	// spreadWords ask whether an update reached every pod.
	spreadWords = regexp.MustCompile(`\b(?:updat\w*|upgrad\w*|versions?|` +
		`rollout|fix|image)\b.*\b(?:every\w*|all|each|fully|both)\b|` +
		`\b(?:every\w*|all|each|any|fully)\b.*\b(?:updated|(?:new|newest|` +
		`latest|old) (?:version|image|release))\b|\bon the old (?:image|` +
		`version)\b|\brollout\b.*\b(?:finish\w*|complete\w*|done|` +
		`through)\b`)
	listStart = regexp.MustCompile(`^(?:please )?(?:show|list|what|which|` +
		`give|why)\b`)
	// reportWords ask for a summary of how things are or were.
	reportWords = regexp.MustCompile(`\b(?:night|overnight|morning|shift|` +
		`daily|status) (?:report|summary|recap|handover)\b|` +
		`\bcatch me up\b|\bwhat did (?:i|we) miss\b|` +
		`\bhow(?:'s| is| are) .*\b(?:doing|holding up)\b|` +
		`\bwhat(?:'s| is) going on\b`)
	// serviceWork is work on a system, not a question about a problem.
	serviceWork = regexp.MustCompile(`\bmaintenance mode\b|` +
		`\b(?:for|before) maintenance\b|\bput it back to\b|\b(?:re-?run|` +
		`run \S+ again|` +
		`\S+ run again)\b|^(?:how|what|is there).*\b(?:to|do i|can i|should i|` +
		`way to) (?:\w+ )?(?:stop|pause|drain|roll ?back|shut ?down|take ` +
		`\S+(?: \S+)? ` +
		`(?:down|offline))\b`)
	// removalWords ask what removing a workload would touch.
	removalWords = regexp.MustCompile(`\b(?:safe|ok|okay|side effects?|` +
		`breaks?|affected|depends?|still|if (?:i|we))\b.*\b(?:remov|` +
		`delet|drop|retir|decommission)\w*|\b(?:remov|delet|drop|retir|` +
		`decommission)\w*\b.*\b(?:safe|safely|side effects?|breaks?|` +
		`affected|depends?|still|breaking|problems?|impact)\b|` +
		`\btak(?:e|ing) it out\b.*\bbreak\w*\b`)
	// usersSee report errors that people run into: a problem.
	usersSee = regexp.MustCompile(`\b(?:users?|customers?|clients?|` +
		`people|ppl)\b.*\b(?:errors?|fail\w*|complain\w*|warnings?)\b|` +
		`\b(?:fail\w*|errors?) (?:for|to) (?:some|many|all|our|the)?` +
		` ?(?:users?|customers?|clients?|people)\b`)
	howMany = regexp.MustCompile(`\bhow many\b|\bwhich (?:users?|` +
		`customers?|clients?)\b|\bwho\b`)
	// repairWorked ask whether a repair held.
	repairWorked = regexp.MustCompile(`\bfix(?:ed)?\b.*\b(?:work(?:ed)?|` +
		`hold(?:ing)?|held|stays?|sure|stopped)\b|\bdid (?:that|this|it|` +
		`(?:my|the|our) \w+) fix\b|\b(?:stopped|gone) after\b.*\bfix\b`)
	// calmWords ask whether a workload can be left alone.
	calmWords = regexp.MustCompile(`\b(?:ok|okay|safe|fine) to (?:leave|` +
		`go)\b|\bsleep\b.*\b(?:about|tonight)\b|\bsurvive the night\b|` +
		`\b(?:leaving|going home)\b.*\b(?:ok|okay|fine|good)\b`)
	// setupWords ask how a workload is built.
	setupWords = regexp.MustCompile(`\b(?:setup|layout|structure|` +
		`architecture)\b|\bhow .*\bis set ?up\b|\bmade of\b`)
	brokenWords = regexp.MustCompile(`\b(?:crash\w*|fail\w*|broken?|dies|` +
		`dead|stuck|leak\w*|errors?|alerts?|down again|restarting)\b`)
	// placeWords ask where a workload runs.
	placeWords = regexp.MustCompile(`\bmoved?\b.*\b(?:node|host|machine)\b|` +
		`\b(?:which|what|another|other|different) (?:node|host|machine)\b|` +
		`\brunning (?:elsewhere|where)\b|\bafter the reschedul\w+\b`)
)

// byPhrase answers the plain wordings; it reports whether it did.
func (q asked) byPhrase(out *AskResponse) bool {
	switch {
	case q.subject.name != "" && plainSettings.MatchString(q.text) &&
		!whyWords.MatchString(q.text) && q.allSettings() != "":
		out.Kind, out.Answer = "state", q.allSettings()
		out.facts = []string{"state"}
	case spreadWords.MatchString(q.text) && !listStart.MatchString(q.text) &&
		!brokenWords.MatchString(q.text):
		out.Kind = "state"
		if q.subject.name == "" {
			q.reply("state", out)
			break
		}
		// Which release the replicas run is the one fact asked for.
		out.Kind, out.facts = "state", []string{"state"}
		out.Answer = cmp.Or(q.spread(), q.state())
	case q.subject.name != "" && placeWords.MatchString(q.text):
		text := q.eachSetting(asked.nodesOf)
		if text == "" {
			q.reply("state", out)
			out.Kind = "state"
			break
		}
		out.Kind, out.Answer = "state", text
		out.facts = []string{"state"}
	case q.subject.name != "" && setupWords.MatchString(q.text) &&
		!brokenWords.MatchString(q.text):
		out.Kind = "state"
		q.reply("state", out)
	case reportWords.MatchString(q.text),
		repairWorked.MatchString(q.text),
		calmWords.MatchString(q.text),
		usersSee.MatchString(q.text) && !howMany.MatchString(q.text):
		out.Kind = "problems"
		q.reply("problems", out)
	default:
		return false
	}
	return true
}

// spread is how many replicas run the newest release.
func (q asked) spread() string {
	return q.eachSetting(func(_ asked, m inventory.Reader,
		id inventory.EntityID) string {
		e, ok := m.Entity(id)
		if !ok {
			return ""
		}
		if _, ok := e.Attribute(kube.AttrUpdatedReplicas); !ok {
			return ""
		}
		return fmt.Sprintf("%.0f of %.0f replicas run the newest release",
			number(e, kube.AttrUpdatedReplicas),
			number(e, kube.AttrReplicas))
	})
}

// eachSetting is one setting of every object of the name.
func (q asked) eachSetting(
	read func(asked, inventory.Reader, inventory.EntityID) string,
) string {
	model := q.s.sources.model.Load()
	if model == nil {
		return ""
	}
	for _, id := range q.subject.ids {
		if fact := read(q, *model, id); fact != "" {
			return sentence(string(id.Kind) + " " + id.Namespace + "/" +
				id.Name + ": " + fact)
		}
	}
	return ""
}
