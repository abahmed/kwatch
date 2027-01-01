package dashboard

import (
	"strings"
	"testing"
)

func TestAskTellsEachNamedWorkload(t *testing.T) {
	s := linkedServer(t, "problems")
	for q, both := range map[string]bool{
		"are web and api ok":              true,
		"web or api, which one is down":   true,
		"web, api status":                 true,
		"is web slow because of api":      false,
		"since when does web wait on api": false,
	} {
		got := askQuestion(t, s, q)
		if has := strings.Contains(got.Answer, "web") &&
			strings.Contains(got.Answer, "api"); has != both {
			t.Errorf("%q: %q, both %t", q, got.Answer, both)
		}
	}
}

func TestAskTellsTheLikelyProblemAndOffersTheRest(t *testing.T) {
	r := sure("problems")
	r.kind.Lead, r.kind.Next, r.kind.Third = .2, "state", "changes"
	s := linkedServer(t, "problems")
	s.SetQuestions(r)
	got := askQuestion(t, s, "hmm web acting weird")
	wantAnswer(t, got, "shop/web")
	if !got.Sure || len(got.Choices) != 2 || got.Choices[0].Kind != "state" {
		t.Errorf("got %+v", got)
	}
	r.kind.Name, r.kind.Next = "changes", "problems"
	s.SetQuestions(r)
	if got := askQuestion(t, s, "hmm web acting weird"); !got.Sure ||
		got.Kind != "changes" || got.Choices[0].Kind != "problems" {
		t.Errorf("got %+v", got)
	}
}

func TestAskComparesTwoWorkloads(t *testing.T) {
	r := sure("state")
	r.kind.Also = "changes"
	s := linkedServer(t, "state")
	s.SetQuestions(r)
	got := askQuestion(t, s, "web vs api, what is different")
	wantAnswer(t, got, "shop/web")
	wantAnswer(t, got, "shop/api")
}

func TestAskGivesTheCommandWhenNothingIsBroken(t *testing.T) {
	s := linkedServer(t, "fix")
	if got := askQuestion(t, s, "rollback web now"); got.Command == "" {
		t.Errorf("no command: %+v", got)
	}
	if got := askQuestion(t, s, "web is down, fix it"); got.Command != "" {
		t.Errorf("offered to stop it: %+v", got)
	}
}

func TestAskKnowsAnOrderFromAnUnclearReading(t *testing.T) {
	r := sure("fix")
	r.kind.Lead, r.kind.Next, r.kind.Third = .1, "other", "problems"
	s := linkedServer(t, "fix")
	s.SetQuestions(r)
	if got := askQuestion(t, s, "rollback web now"); got.Command !=
		"kubectl rollout undo deployment/web -n shop" {
		t.Errorf("got %+v", got)
	}
}
