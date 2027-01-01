package dashboard

import (
	"strings"
	"testing"
)

func TestAskExplainsAWord(t *testing.T) {
	// The model reads each as a problem: it has no reading for a word.
	s := linkedServer(t, "problems")
	for q, want := range map[string]string{
		"what does OOMKilled mean": "more memory " +
			"than its limit",
		"what is a CrashLoopBackOff":                     "over and over",
		"is CrashLoopBackOff bad?":                       "over and over",
		"explain ImagePullBackOff":                       "can't download",
		"what is exit code 137":                          "killed by force",
		"service has no endpoints, what does that mean?": "no ready pod",
		"what does Pending mean":                         "not running yet",
		"what's a daemonset?":                            "every node",
	} {
		got := askQuestion(t, s, q)
		if !strings.Contains(got.Answer, want) || got.Kind != "other" {
			t.Errorf("%q: %s %q, want %q", q, got.Kind, got.Answer, want)
		}
	}
}

func TestAskKeepsAWordThatAsksForMore(t *testing.T) {
	s := linkedServer(t, "problems")
	for _, q := range []string{"what is pending", "why was web OOMKilled",
		"is web in CrashLoopBackOff", "explain the CrashLoopBackOff on web",
		"what does the crashloop mean for users", "are pods evicted",
		"what pods are pending",
		"explain what i should do to get the pod back",
		"is the pod ok", "are pods ok", "is the ingress normal"} {
		if got := askQuestion(t, s, q); got.Kind == "other" {
			t.Errorf("%q: explained a word: %q", q, got.Answer)
		}
	}
}

func TestAskSaysItsOwnLicense(t *testing.T) {
	s := linkedServer(t, "problems")
	failed := map[string]string{}
	s.SetComponentErrors(func() map[string]string { return failed })
	wantAnswer(t, askQuestion(t, s, "my license key says expired"),
		"kwatch's own license is working")
	failed["license"] = "license_ending"
	wantAnswer(t, askQuestion(t, s, "is the license ok?"), "ends soon")
}

func TestAskSaysWhatItCanTellOfAWorkload(t *testing.T) {
	s := linkedServer(t, "other")
	wantAnswer(t, askQuestion(t, s, "tune web indexes for me"),
		"For shop/web it can tell what is wrong")
	if got := askQuestion(t, s, "can u restart web"); got.Command == "" {
		t.Errorf("no command: %+v", got)
	}
}

func TestAskSaysItDoesNotScan(t *testing.T) {
	s := linkedServer(t, "impact")
	wantAnswer(t, askQuestion(t, s, "is web affected by the openssl CVE"),
		"does not scan for vulnerabilities")
}

func TestAskExplainsAWordAndAnswersTheRest(t *testing.T) {
	s := linkedServer(t, "problems")
	got := askQuestion(t, s, "what does evicted mean and is it happening to web")
	wantAnswer(t, got, "removed from its node")
	wantAnswer(t, got, "shop/web")
}
