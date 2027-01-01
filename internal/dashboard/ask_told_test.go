package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func toldLines(lines ...incident.SaidLine) func([]incident.Incident) {
	return func(items []incident.Incident) {
		items[0].Said = incident.Account{At: askAt, Lines: lines}
		items[0].Steps = []incident.FixStep{{Text: "Look at it",
			Command: "kubectl describe deployment api -n shop"}}
	}
}

func TestAskSaysTheCauseOfTheMessage(t *testing.T) {
	change := toldLines(
		incident.SaidLine{Text: "api in shop keeps crashing."},
		incident.SaidLine{Text: "Likely cause: a bad image (error:", Why: true},
		incident.SaidLine{Text: "a long quote", Code: true, Why: true},
		incident.SaidLine{Text: ").", Why: true},
		incident.SaidLine{Text: "It changed at 14:18 UTC. Confirmed.",
			Why: true},
		incident.SaidLine{Text: "Service api can't serve traffic."})
	s := askAbout(t, "problems", change)
	got := askQuestion(t, s, "why is api failing")
	wantAnswer(t, got, "Likely cause: a bad image. It changed at 14:18.")
	for _, no := range []string{"quote", "UTC", "Confirmed", "serve"} {
		if strings.Contains(got.Answer, no) {
			t.Errorf("%q has %q", got.Answer, no)
		}
	}
}

func TestAskGivesTheFixOfTheMessage(t *testing.T) {
	s := askAbout(t, "fix", toldLines(incident.SaidLine{
		Text: "Fix: raise the memory limit above 32Mi.", Action: true}))
	got := askQuestion(t, s, "how do I fix api")
	wantAnswer(t, got, "Raise the memory limit above 32Mi.")
	if got.Command != "" {
		t.Errorf("command %q", got.Command)
	}
}

func TestAskSaysWhichObjectToCreate(t *testing.T) {
	s := askAbout(t, "fix", func(items []incident.Incident) {
		toldLines()(items)
		items[0].Problem = "api is failing because config map " +
			"api-config does not exist"
		items[0].ProblemFull = items[0].Problem
	})
	wantAnswer(t, askQuestion(t, s, "how do I fix api"),
		"Create the configmap api-config in shop, or correct the name")
}

func TestAskDoesNotCallALookAFix(t *testing.T) {
	for _, command := range []string{
		"kubectl rollout status deployment/api -n shop",
		"kubectl get configmap x -n shop -o yaml",
		"kubectl logs deploy/api -n shop --previous"} {
		if !onlyLooks(command) {
			t.Errorf("%q changes nothing", command)
		}
	}
	if onlyLooks("kubectl rollout undo deployment/api -n shop") {
		t.Error("an undo is a repair")
	}
}

func TestAskNamesTheMissingObjectWhateverTheTitle(t *testing.T) {
	change := func(items []incident.Incident) {
		toldLines()(items)
		items[0].Cause.Mode = explain.ModeMissing
	}
	wantAnswer(t, askQuestion(t, askAbout(t, "problems", change),
		"why is api failing"),
		"The configmap api-config in shop does not exist.")
	wantAnswer(t, askQuestion(t, askAbout(t, "fix", change),
		"how do I fix api"), "Create the configmap api-config in shop")
}

func TestAskDropsAnIntroductionWithoutItsQuote(t *testing.T) {
	s := askAbout(t, "problems", toldLines(
		incident.SaidLine{Text: "It needs 64 CPU.", Why: true},
		incident.SaidLine{Text: "The scheduler says", Why: true},
		incident.SaidLine{Text: "0/1 nodes are available", Code: true,
			Why: true}))
	got := askQuestion(t, s, "why is api failing")
	wantAnswer(t, got, "It needs 64 CPU. Started")
}

func TestAskReadsAMissingImageFromTheKubelet(t *testing.T) {
	for _, kind := range []string{"problems", "fix"} {
		s := askAbout(t, kind, toldLines())
		tm := askModel(t)
		tm.observe(inventory.CoreID(kube.KindContainer, "shop",
			"api-1-x/app"), map[string]inventory.Value{
			kube.AttrImage:       inventory.Text("busybox:nope"),
			kube.AttrStateReason: inventory.Text("ImagePullBackOff"),
			kube.AttrMessage: inventory.Text("Back-off pulling image: rpc " +
				"error: code = NotFound desc = failed to pull and unpack " +
				"image: not found")})
		s.SetModel(tm.m)
		want := map[string]string{
			"problems": "The registry has no image busybox:nope.",
			"fix":      "busybox:nope does not exist."}[kind]
		wantAnswer(t, askQuestion(t, s, "api, please tell"), want)
	}
}

func TestAskReadsAMissingReferenceFromTheMessage(t *testing.T) {
	s := askAbout(t, "fix", toldLines(incident.SaidLine{Why: true,
		Text: "Likely cause: a reference to configuration that does not " +
			`exist (error: secret "db-login" not found).`}))
	wantAnswer(t, askQuestion(t, s, "how do I fix api"),
		"Create the secret db-login in shop, or correct the name")
}
