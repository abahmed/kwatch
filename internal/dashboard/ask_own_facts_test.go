package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/question"
)

func TestANearFactIsTheWholeAnswer(t *testing.T) {
	kind := question.Kind{Name: "other", Lead: .9, Topic: "self_licence",
		TopicLead: .9, Fact: "license_multi", FactNear: .6}
	got := askQuestion(t, askServer(t, fixedReader{kind}), "two clusters?")
	if got.Answer != ownFacts["license_multi"] {
		t.Errorf("near: %q", got.Answer)
	}
	kind.FactNear = .2
	got = askQuestion(t, askServer(t, fixedReader{kind}), "two clusters?")
	if !strings.HasPrefix(got.Answer, "kwatch is free during") {
		t.Errorf("far: %q", got.Answer)
	}
}

func TestOwnFactsAreShortAndNameNoAmount(t *testing.T) {
	for id, text := range ownFacts {
		if len(strings.Fields(text)) > 45 || strings.ContainsAny(text, "€") ||
			strings.Contains(text, "$9") {
			t.Errorf("%s: %q", id, text)
		}
	}
}
