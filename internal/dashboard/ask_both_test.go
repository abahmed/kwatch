package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func TestAskAnswersTwoCloseFacts(t *testing.T) {
	for _, c := range []struct {
		first, also, q string
		want           []string
		not            string
	}{
		{"state", "changes", "which version of web is out and when did it change",
			[]string{"2 of 2 replicas ready", "Latest release: "}, ""},
		{"changes", "state", "what did web get last and is it up",
			[]string{"Latest release: ", "2 of 2 replicas ready"}, ""},
		{"changes", "state", "what did everything get last and is it up",
			[]string{"Latest release: "}, "name it"},
		{"state", "changes", "which version is out",
			[]string{"Latest release: "}, "name it"},
		{"impact", "state", "who uses api and is it up",
			[]string{"Affected: ", "1 of 3 replicas ready"}, ""},
		{"state", "impact", "what does web talk to and who is affected",
			[]string{"2 of 2 replicas ready"}, "Nothing is affected"},
		{"problems", "state", "how is web and how many run",
			[]string{"shop/web is healthy.", "2 of 2 replicas ready"}, ""},
		{"logs", "problems", "api tail and what does it mean",
			[]string{"PAYMENT_URL must be set. ", "Open problem: api in shop"}, ""},
	} {
		t.Run(c.first+" and "+c.also+" "+c.q, func(t *testing.T) {
			s := askServer(t, fixedReader{question.Kind{Name: c.first,
				Next: c.also, Also: c.also, Lead: .6}})
			got := askQuestion(t, s, c.q)
			from := 0
			for _, want := range c.want {
				at := strings.Index(got.Answer[from:], want)
				if at < 0 {
					t.Fatalf("%q lacks %q in its place", got.Answer, want)
				}
				from += at
			}
			if !got.Sure ||
				(c.not != "" && strings.Contains(got.Answer, c.not)) {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestAskTellsOneFactForOneClearQuestion(t *testing.T) {
	for _, c := range []struct{ first, also, q, want, not string }{
		{"state", "changes", "which version of web is out",
			"2 of 2 replicas ready", "Latest release"},
		{"problems", "state", "how is web", "shop/web is healthy.",
			"replicas ready"},
		{"changes", "state", "what did web get last and nothing else",
			"Latest release: ", "replicas ready"},
	} {
		s := askServer(t, fixedReader{question.Kind{Name: c.first,
			Next: c.also, Also: c.also, Lead: .6}})
		got := askQuestion(t, s, c.q)
		if !got.Sure || !strings.Contains(got.Answer, c.want) ||
			strings.Contains(got.Answer, c.not) {
			t.Errorf("%q: %+v", c.q, got)
		}
	}
}

func TestAskQuotesTheErrorOnce(t *testing.T) {
	s := askServer(t, fixedReader{question.Kind{Name: "problems",
		Next: "logs", Also: "logs", Lead: .3}})
	items := askIncidents()
	items[0].Problem = `api in shop stops with "panic: PAYMENT_URL ` +
		`must be set"`
	items[0].ProblemFull = items[0].Problem
	s.SetIncidents(&fakeIncidents{items: items})
	got := askQuestion(t, s, "recent errors of api")
	if strings.Count(got.Answer, "PAYMENT_URL must be set") != 1 {
		t.Errorf("got %q", got.Answer)
	}
}
