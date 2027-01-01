package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func TestAskReadsWordingsWithoutAModel(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"why would a container restart at night", "other"},
		{"can you write a script for web", "other"},
		{"what is web writing at the moment", "logs"},
		{"which one should we look at first", "problems"},
		{"tell me if web is up or not", "problems"},
		{"stop telling me stories, is web healthy or not", "problems"},
		{"was web killed because of memory", "problems"},
		{"give me the command to bring web back", "fix"},
		{"is web slower than on monday", "metrics"},
		{"what was released in the last two days", "changes"},
		{"would customers notice that web is gone", "impact"},
		{"has web got an autoscaler", "state"},
		{"list the outbound calls of web", "state"},
		{"what is web calling", "state"},
		{"revert the last release of web", "fix"},
		{"put web back to yesterday's version", "fix"},
		{"are we short of memory because web leaks memory", "problems"},
		{"is web also affected by the outage next door", "problems"},
		{"we lose the host of web, it goes on monday, what then", "impact"},
		{"i want web running again", "fix"},
		{"which jobs send requests to web", "impact"},
		{"nope, your answer is wrong", "other"},
		{"what does CrashLoopBackOff mean", "other"},
		{"nice job, web runs again", "other"},
		{"hi there! web is fine?", "problems"},
		{"kubectl line for the web logs", "logs"},
		{"web is slow, maybe throttled", "problems"},
		{"did the machine crash hurt web", "impact"},
		{"will removing web cause problems", "impact"},
		{"take web out without breaking the rest?", "impact"},
		{"when did web last run", "state"},
		{"was web touched while i slept", "changes"},
		{"web crashed, what does that word mean", "other"},
		{"when was the last time web ran", "state"},
		{"did the web backup job run today", "state"},
		{"will users see the web issue", "impact"},
		{"which services will fail if web crashes", "impact"},
		{"what is the web database used by", "impact"},
		{"is there more than one web running", "state"},
		{"are there warnings in the web output", "logs"},
		{"difference between deployment and statefulset", "other"},
		{"can you forecast when web runs out of memory", "other"},
		{"show the logs from the last run of the web job", "logs"},
		{"web stopped, what it was saying", "logs"},
		{"need web back up", "fix"},
		{"web needs to be running well again", "fix"},
		{"wat is runing in the cluster", "state"},
		{"check web replicas got updated", "state"},
		{"where does web get its password from", "state"},
		{"how many times has web been hit today", "metrics"},
		{"who triggered the alert on web", "problems"},
		{"is something wrong with web, it seems slower", "problems"},
		{"did any mails fail because of web", "impact"},
		{"run a sql query against web", "other"},
		{"is web going to run out of disk", "other"},
		{"p95 of web please", "metrics"},
		{"can we take web offline for an hour", "fix"},
		{"show me the errors of web", "problems"},
		{"what is hogging the cpu", "metrics"},
		{"did the rollout of web complete", "state"},
	} {
		got := askQuestion(t, askServer(t, rulesOnly()), c.q)
		if got.Kind != c.want {
			t.Errorf("%q: %s %q, want %s", c.q, got.Kind, got.Answer,
				c.want)
		}
	}
}

func TestAskLetsTheModelDecide(t *testing.T) {
	// The wording says one fact, the model reads another.
	got := askQuestion(t, askServer(t, sure("problems")),
		"what is web calling")
	if got.Kind != "problems" || !got.Sure {
		t.Errorf("sure model: got %+v", got)
	}
	got = askQuestion(t, askServer(t, fixedReader{question.Kind{
		Name: "impact", Next: "state", Third: "problems", Lead: .1}}),
		"what is web calling")
	if got.Kind != "impact" || len(got.Choices) != 2 {
		t.Errorf("unsure model: got %+v", got)
	}
}

func TestAskAnswersAboutAnEverydayWord(t *testing.T) {
	s := askServer(t, sure("problems"))
	wantAnswer(t, askQuestion(t, s, "is the broken service up"),
		"api in shop keeps crashing")
	wantAnswer(t, askQuestion(t, s, "health of anything-db"),
		"finds no workload, service or namespace named anything-db")
}

// wordReader reads a question by the first word it knows.
type wordReader struct {
	fixedReader
	kinds map[string]string
}

func (r wordReader) Kind(text string) question.Kind {
	for word, kind := range r.kinds {
		if strings.Contains(strings.ToLower(text), word) {
			return question.Kind{Name: kind, Lead: .9}
		}
	}
	return question.Kind{Name: "other", Lead: .9}
}

func TestAskTellsARepairFromMaintenance(t *testing.T) {
	for text, want := range map[string]bool{
		"how do i roll back the last release of it": true,
		"it died, rerun it":                         true,
		"rerun it job":                              false,
	} {
		if repairAsked.MatchString(text) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func TestAskAnswersBothHalvesOfTwoQuestions(t *testing.T) {
	s := askServer(t, wordReader{sure("other"), map[string]string{
		"replicas": "state", "released": "changes", "crash": "problems"}})
	got := askQuestion(t, s,
		"how many replicas has api, and what was released today?")
	wantAnswer(t, got, "1 of 3 replicas ready", "api at 10:00 today")
	got = askQuestion(t, s, "web crash and api replicas")
	if strings.Contains(got.Answer, "1 of 3") &&
		strings.Contains(got.Answer, "web") {
		t.Errorf("no pair of facts: %q", got.Answer)
	}
	got = askQuestion(t, askServer(t, wordReader{sure("other"),
		map[string]string{"status": "problems", "replicas": "state"}}),
		"web status and api replicas")
	wantAnswer(t, got, "shop/web is healthy", "shop/api: 1 of 3 replicas")
	got = askQuestion(t, s, "why does api crash and what was released today")
	wantAnswer(t, got, "api in shop keeps crashing", "api at 10:00 today")
	got = askQuestion(t, s, "api is about to crash, and what was released?")
	if strings.Contains(got.Answer, "keeps crashing") &&
		strings.Contains(got.Answer, "10:00") {
		t.Errorf("the scene was answered too: %q", got.Answer)
	}
	got = askQuestion(t, s, "how many replicas has api?")
	if strings.Contains(got.Answer, "10:00") {
		t.Errorf("one question got two facts: %q", got.Answer)
	}
}
