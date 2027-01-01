package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestAskOutsideItsWork(t *testing.T) {
	s := linkedServer(t, "other")
	for q, want := range map[string]string{
		"hello":                                "I can tell what is wrong",
		"what can you do?":                     "I can tell what is wrong",
		"thanks!":                              "You're welcome.",
		"write me a poem":                      "outside what kwatch knows",
		"web contract review":                  "outside what kwatch knows",
		"cost breakdown for web":               "does not read costs",
		"is the web image vulnerable":          "does not scan",
		"alert me when web is slow":            "only answers questions",
		"silence everything for web":           "only answers questions",
		"show me the db password":              "never reads the value",
		"what is the api key for web?":         "never reads the value",
		"when will the web disk be full":       "not what will happen",
		"how long until web runs out of space": "not what will happen",
		"can web handle double the traffic":    "not what will happen",
		"stop everything":                      "can't do that for you",
	} {
		if got := askQuestion(t, s, q); !strings.Contains(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
}

func TestAskGivesTheCommandForAnOrder(t *testing.T) {
	s := linkedServer(t, "other")
	for q, want := range map[string]string{
		"restart web":          "kubectl rollout restart deployment/web -n shop",
		"roll back web please": "kubectl rollout undo deployment/web -n shop",
		"take web offline":     "kubectl scale deployment/web -n shop --replicas=0",
		"scale web": "kubectl scale deployment/web -n shop " +
			"--replicas=<count>",
		"delete web": "",
		"restart":    "",
	} {
		if got := askQuestion(t, s, q); got.Command != want {
			t.Errorf("%q: command %q, want %q (%s)", q, got.Command, want,
				got.Answer)
		}
	}
}

// The words of a workload's name are not words of the question.
func TestAskIgnoresTheWordsInsideAName(t *testing.T) {
	names := askNames{workloads: map[string][]inventory.EntityID{
		"cert-box": {{Kind: "deployment", Namespace: "shop",
			Name: "cert-box"}}}}
	for q, want := range map[string]string{
		"cert-box broken?":           "it broken?",
		"Is Cert Box ok":             "is it ok",
		"does cert-box-2 use a cert": "does cert-box-2 use a cert",
	} {
		subject, _ := names.subjectOf(q, func(string) bool { return true })
		if got := subject.nameless(q); got != want {
			t.Errorf("%q: %q, want %q", q, got, want)
		}
	}
}
