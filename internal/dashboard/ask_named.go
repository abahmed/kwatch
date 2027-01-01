package dashboard

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/question"
)

// maxNamed bounds the workloads one answer tells about.
const maxNamed = 3

// listWords join names that a question asks about alike.
var listWords = map[string]bool{"and": true, "or": true, "vs": true,
	"versus": true, "than": true, "nor": true, "&": true, "+": true}

// listed are the workloads named side by side in spoken, as in "web and
// api"; nil unless there are two or three. Names further apart are not a
// list: "is web slow because of api" is about web.
func (n askNames) listed(spoken string) []askSubject {
	words := strings.FieldsFunc(spoken, func(r rune) bool {
		return r == ' ' || r == '/' || r == ','
	})
	var out []askSubject
	last := -1
	for i, w := range words {
		w = strings.ToLower(w)
		if len(n.workloads[w]) == 0 || slices.ContainsFunc(out,
			func(a askSubject) bool { return a.name == n.workloads[w][0].Name }) {
			continue
		}
		if last >= 0 && slices.ContainsFunc(words[last+1:i],
			func(between string) bool { return !listWords[between] }) {
			return nil
		}
		one := askSubject{name: n.workloads[w][0].Name, ids: n.workloads[w]}
		one.narrow()
		out, last = append(out, one), i
	}
	if len(out) < 2 || len(out) > maxNamed {
		return nil
	}
	return out
}

// eachNamed tells the same one fact for every workload of the list, the
// first of which out already answers.
func (q asked) eachNamed(
	list []askSubject, spoken string, kind question.Kind, out *AskResponse,
) {
	if len(list) == 0 || !out.Sure || len(out.facts) != 1 ||
		!slices.Contains([]string{"problems", "state", "changes",
			"metrics", "impact"}, out.facts[0]) {
		return
	}
	parts := []string{}
	for _, subject := range list {
		if subject.name == q.subject.name {
			parts = append(parts, closed(out.Answer))
			continue
		}
		one := q
		one.subject = subject
		told := AskResponse{Links: []AskLink{}, Sure: true}
		one.tell(spoken, kind, &told)
		if !slices.Equal(told.facts, out.facts) ||
			slices.Contains(parts, closed(told.Answer)) {
			return
		}
		parts = append(parts, closed(told.Answer))
		for _, link := range told.Links {
			if len(out.Links) < 3 && !slices.Contains(out.Links, link) {
				out.Links = append(out.Links, link)
			}
		}
	}
	out.Answer = strings.Join(parts, " ")
}
