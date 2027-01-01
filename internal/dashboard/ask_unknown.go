package dashboard

import (
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

// A plain word such as "web" names a workload by where it stands: "logs
// of web", "is web using", "the web logs". When kwatch has no such
// workload the answer must say so, not tell about something else.
var namePlaces = []*question.Pattern{
	question.Words(`\b(?:logs?|lines|errors?|usage|memory|cpu|ram|` +
		`latency|traffic|restarts?|status|health|owner|trace) (?:of|for|from) ` +
		`(?:the )?([a-z][a-z0-9]{2,})(?: (?:now|right now|today|` +
		`yesterday|please|since .*|over .*|this .*|last .*|in the .*))?$`),
	question.Words(`^(?:how much [a-z ]+ )?(?:why is|is|does|did|has|` +
		`why does|when did) (?:the )?([a-z][a-z0-9]{2,}) (?:use|using|close|` +
		`down|up|ok|okay|healthy|failing|crashing|slow|broken|running|log|` +
		`crash|fail|restart|keep)\b`),
	question.Words(`\bhow much [a-z ]+ (?:is|does) (?:the )?` +
		`([a-z][a-z0-9]{2,}) us(?:e|ing)$`),
	question.Words(`\b(?:in|show|tail|get|read|check) (?:me )?the ` +
		`([a-z][a-z0-9]{2,}) logs?\b`),
}

// commonWords stand in those places without naming a workload.
var commonWords = wordSet(`all and any anything anyone app application apps
	cluster clusters container containers crash crashed crashes cron customer
	customers default deployment deployments error errors every everything
	everyone failed failing failure host it its job jobs kube kubelet
	kubernetes kwatch last latest line lines log machine machines message
	mine namespace namespaces network new node nodes old one other our pod
	pods previous prod production raw recent release rollout same server
	servers service services site software someone something staging startup
	storage system that the them there these they things this those today
	tool user users what which who workload workloads yesterday you your
	stuck recent streaming claims backup batch public private internal
	external critical current next another
	between whch wich teh evry
	access application audit build cpu disk event events full memory
	pipeline problem restart security thing traffic update volume volumes`)

func wordSet(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(text) {
		out[w] = true
	}
	return out
}

func namedByPlace(text string, n askNames) string {
	for _, place := range namePlaces {
		m := place.FindStringSubmatch(text)
		if m == nil || commonWords[m[1]] || notNames[m[1]] ||
			len(n.workloads[m[1]]) > 0 || n.spaces[m[1]] != "" {
			continue
		}
		return m[1]
	}
	return ""
}
