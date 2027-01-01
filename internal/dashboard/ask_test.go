package dashboard

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/question"
)

func TestAskSubject(t *testing.T) {
	s := askServer(t, sure("problems"))
	names := s.askNames(askIncidents())
	for q, want := range map[string]string{
		"is api ok":                        "shop/api",
		"why is the Payments API down?":    "shop/payments-api",
		"what about payments-api":          "shop/payments-api",
		"anything wrong in shop":           "namespace shop",
		"shop/web status":                  "shop/web",
		"is everything fine":               "the cluster",
		"why is it crash-looping":          "the cluster",
		"is billing-worker up":             "unknown billing-worker",
		"is the database fine":             "unknown database",
		"whats up with teh paymnts-api":    "shop/payments-api",
		"is paymants-api ok":               "shop/payments-api",
		"logs of cahce":                    "data/cache",
		"is the checkout service healthy":  "unknown checkout",
		"which service is broken":          "the cluster",
		"logs of billing":                  "unknown billing",
		"how much memory is reports using": "unknown reports",
		"is catalog close to its limit":    "unknown catalog",
		"any errors in the catalog logs":   "unknown catalog",
		"memory usage of pods":             "the cluster",
		"is everything ok":                 "the cluster",
		"show me the latest logs":          "the cluster",
	} {
		t.Run(q, func(t *testing.T) {
			a, _ := names.subjectOf(q, sure("").Known)
			got := a.label()
			if a.unknown != "" {
				got = "unknown " + a.unknown
			}
			if got != want {
				t.Errorf("%q: %s, want %s", q, got, want)
			}
		})
	}
}

func TestAskAnswers(t *testing.T) {
	for _, c := range []struct {
		kind, q string
		want    []string
	}{
		{"problems", "is api ok", []string{"api in shop keeps crashing.",
			"It started at 14:20 today, 2 minutes after a change to "}},
		{"problems", "is web ok", []string{"shop/web is healthy."}},
		{"problems", "did web break",
			[]string{"Nothing is open now.", "can't pull its image"}},
		{"problems", "since when is web broken",
			[]string{"Nothing is open now."}},
		{"problems", "what broke yesterday",
			[]string{"ran out of memory", "resolved after 12 minutes"}},
		{"problems", "did api break yesterday",
			[]string{"kwatch holds no issue for shop/api yesterday."}},
		{"problems", "what broke last month",
			[]string{"kwatch keeps 7 days"}},
		{"problems", "is ghost-svc ok", []string{"no workload", "ghost-svc"}},
		{"changes", "what changed", []string{"Latest release: deployment " +
			"shop/api at 10:00 today (image 1.4 → 1.5), healthy."}},
		{"changes", "what changed for web yesterday",
			[]string{"One release yesterday:", "environment"}},
		{"changes", "did cache change",
			[]string{"no release of data/cache"}},
		{"impact", "who is affected", []string{"Affected:"}},
		{"impact", "does web affect users", []string{"Nothing is affected."}},
		{"fix", "how do I fix it", []string{"Put PAYMENT_URL back"}},
		{"logs", "show logs of api",
			[]string{"panic: PAYMENT_URL must be set"}},
		{"logs", "show logs of web", []string{"holds no log lines"}},
		{"state", "how many replicas of api",
			[]string{"1 of 3 replicas ready", "image api:1.5"}},
		{"metrics", "cpu of api", []string{"has no reading for shop/api now"}},
		{"other", "write me a poem", []string{"I can tell what is wrong"}},
	} {
		t.Run(c.q, func(t *testing.T) {
			got := askQuestion(t, askServer(t, sure(c.kind)), c.q)
			for _, want := range c.want {
				if !strings.Contains(got.Answer, want) {
					t.Errorf("%q: %q lacks %q", c.q, got.Answer, want)
				}
			}
		})
	}
}

func TestAskOffersTheRestWhenUnsure(t *testing.T) {
	for _, c := range []struct {
		first, next, want string
	}{
		{"impact", "problems", "Affected: deployment api"},
		{"fix", "other", "For deployment shop/api: Put PAYMENT_URL back"},
		{"other", "problems", "kwatch can't tell that. It can tell what is"},
	} {
		t.Run(c.next, func(t *testing.T) {
			s := askServer(t, fixedReader{question.Kind{Name: c.first,
				Next: c.next, Lead: .2}})
			got := askQuestion(t, s, "hmm that thing")
			if !got.Sure || !strings.HasPrefix(got.Answer, c.want) ||
				!slices.ContainsFunc(got.Choices, func(o AskChoice) bool {
					return o.Kind == c.next
				}) {
				t.Errorf("got %+v, want %q", got, c.want)
			}
		})
	}
}

func TestAskListsSeveralOpenProblems(t *testing.T) {
	s := askServer(t, sure("problems"))
	items := askIncidents()
	items[2].State, items[2].Resolved = incident.Open, time.Time{}
	s.SetIncidents(&fakeIncidents{items: items})
	got := askQuestion(t, s, "is anything broken")
	if !strings.HasPrefix(got.Answer, "2 problems are open: api in shop") ||
		len(got.Links) != 2 || got.Links[0].ID != "inc-api" {
		t.Errorf("got %+v", got)
	}
}

func TestAskAnswersThePickedChoice(t *testing.T) {
	s := askServer(t, fixedReader{question.Kind{Name: "changes",
		Next: "state", Lead: .2}})
	got := askQuestion(t, s, "api, that thing")
	if len(got.Choices) != 2 || got.Choices[0].Kind != "state" {
		t.Fatalf("choices %+v", got.Choices)
	}
	w := post(s, "/api/ask", `{"q":"api, that thing","as":"state"}`, nil)
	if !strings.Contains(w.Body.String(), "1 of 3 replicas") {
		t.Errorf("the picked fact is missing: %s", w.Body)
	}
}
