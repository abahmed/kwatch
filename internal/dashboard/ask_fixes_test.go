package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func wantAnswer(t *testing.T, got AskResponse, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got.Answer, w) {
			t.Errorf("%q lacks %q", got.Answer, w)
		}
	}
}

// askAbout is askServer over changed incidents.
func askAbout(
	t *testing.T, kind string, change func([]incident.Incident),
) *Server {
	s := askServer(t, sure(kind))
	items := askIncidents()
	change(items)
	s.SetIncidents(&fakeIncidents{items: items})
	return s
}

func firstRun(s *Server, started time.Time) {
	s.SetSelf(func() (health.SelfReport, bool) {
		return health.SelfReport{StartedAt: started}, true
	})
}

func TestAskCountsSettlingIssuesInAPeriod(t *testing.T) {
	s := askAbout(t, "problems", func(items []incident.Incident) {
		items[0].State = incident.Settling
	})
	wantAnswer(t, askQuestion(t, s, "any problems this week"),
		"api in shop keeps crashing")
}

func TestAskSaysLikelyCauseOnce(t *testing.T) {
	s := askAbout(t, "problems", func(items []incident.Incident) {
		items[0].Cause, items[0].Likely = nil, "Likely cause: a setting."
	})
	got := askQuestion(t, s, "is api ok")
	wantAnswer(t, got, "Likely cause: a setting. Started 14:20 today.")
	if strings.Count(got.Answer, "Likely") != 1 {
		t.Errorf("doubled: %q", got.Answer)
	}
}

func TestAskReadsMistypedNames(t *testing.T) {
	s := askServer(t, sure("problems"))
	wantAnswer(t, askQuestion(t, s, "whats up with teh paymnts-api"),
		"shop/payments-api is healthy.")
	wantAnswer(t, askQuestion(t, askServer(t, sure("logs")),
		"logs of paymnts-api"), "payments-api")
	got := askNames{spaces: map[string]string{"cart-a": "cart-a",
		"cart-b": "cart-b"}}
	a, _ := got.subjectOf("is cart-x ok", sure("").Known)
	if len(a.choices) != 2 || eitherOf(a.choices) != "cart-a or cart-b" {
		t.Errorf("choices %v", a.choices)
	}
}

func TestAskFindsTheLineAnIssueHolds(t *testing.T) {
	for name, change := range map[string]func([]incident.Incident){
		"cause": func(items []incident.Incident) {
			items[0].Facts = nil
			items[0].Cause = &rootcause.CauseRecord{
				Root: items[0].Root, SharedError: "FATAL variable X unset"}
		},
		"member": func(items []incident.Incident) {
			items[0].Facts = nil
			for k, f := range items[0].Members {
				f.Evidence = []detection.Evidence{{
					Label: detection.EvidenceError,
					Value: "FATAL variable X unset"}}
				items[0].Members[k] = f
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := askAbout(t, "logs", change)
			wantAnswer(t, askQuestion(t, s, "show me the logs of api"),
				"FATAL variable X unset")
		})
	}
}

func TestAskSaysSinceWhenItWatches(t *testing.T) {
	s := askServer(t, sure("problems"))
	firstRun(s, askAt.Add(-time.Hour))
	wantAnswer(t, askQuestion(t, s, "did cache break yesterday"),
		"kwatch has watched this cluster since 14:00 today.")
	s = askServer(t, sure("problems"))
	firstRun(s, askAt.Add(-41*time.Minute))
	wantAnswer(t, askQuestion(t, s, "is api ok"), "Seen since 14:20 today.")
}

func TestAskRules(t *testing.T) {
	for q, want := range map[string][]string{
		"will it crash again tonight": {"not what will happen.",
			"api in shop keeps crashing"},
		"restart api for me": {"kwatch only reads the cluster.",
			"Put PAYMENT_URL back"},
		"delete the api": {"kwatch only reads the cluster."},
		"scale web":      {"kwatch only reads the cluster, so it can't"},
		"who got paged":  {"no record of who was told"},
		"api??":          {"api in shop keeps crashing"},
		"web":            {"shop/web is healthy."},
	} {
		t.Run(q, func(t *testing.T) {
			s := askServer(t, rulesOnly())
			wantAnswer(t, askQuestion(t, s, q), want...)
		})
	}
}

func TestAskSaysWhoWasTold(t *testing.T) {
	s := askServer(t, rulesOnly())
	s.SetDeliveryTrail(func(string) []DeliveryAttempt {
		return []DeliveryAttempt{{At: askAt.Add(-time.Minute),
			Channel: "slack", Kind: "incident", Result: deliveredOK}}
	})
	wantAnswer(t, askQuestion(t, s, "who was told about api"),
		"Slack: sent at 14:59 today.")
}

func TestAskGivesTheCommandApart(t *testing.T) {
	got := askQuestion(t, askServer(t, sure("fix")), "how do I fix api")
	if got.Command != "kubectl -n shop edit configmap api-config" ||
		strings.Contains(got.Answer, "kubectl") {
		t.Errorf("got %+v", got)
	}
}
