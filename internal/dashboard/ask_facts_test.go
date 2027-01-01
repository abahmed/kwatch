package dashboard

import (
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestAskNamesTheMissingVariable(t *testing.T) {
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	for name, c := range map[string]struct{ env, want string }{
		"not declared": {"PORT", "Add PAYMENT_URL to the env of " +
			"deployment/api"},
		"declared":               {"PORT PAYMENT_URL", "Read the output"},
		"may come from a source": {kube.EnvFromMark, "Read the output"},
	} {
		t.Run(name, func(t *testing.T) {
			// The members carry no evidence, as between two restarts.
			s := askAbout(t, "fix", func(items []incident.Incident) {
				items[0].Facts = nil
				items[0].Cause = &rootcause.CauseRecord{Root: api,
					SharedError: "FATAL required environment variable " +
						"PAYMENT_URL is not set"}
				items[0].Steps = []incident.FixStep{{
					Text:    "Read the output",
					Command: "kubectl logs deploy/api -n shop --previous"}}
			})
			tm := askModel(t)
			tm.observe(api, map[string]inventory.Value{
				kube.AttrTemplateHash: inventory.Text("h"),
				kube.AttrTemplateEnv:  inventory.Text(c.env)})
			s.SetModel(tm.m)
			got := askQuestion(t, s, "how do I fix api")
			wantAnswer(t, got, c.want)
			if c.env == "PORT" &&
				got.Command != "kubectl -n shop edit deployment/api" {
				t.Errorf("command %q", got.Command)
			}
		})
	}
}

func TestAskKeepsARepairThatIsKnown(t *testing.T) {
	got := askQuestion(t, askServer(t, sure("fix")), "how do I fix api")
	wantAnswer(t, got, "Put PAYMENT_URL back")
}

func TestAskDoesNotCallTheLastRestartTheStart(t *testing.T) {
	s := askServer(t, sure("problems"))
	tm := askModel(t)
	tm.observe(inventory.CoreID(kube.KindPod, "shop", "api-1-x"),
		map[string]inventory.Value{kube.AttrCreated: inventory.
			Time(askAt.Add(-6 * 24 * time.Hour))})
	tm.observe(inventory.CoreID(kube.KindContainer, "shop", "api-1-x/app"),
		map[string]inventory.Value{kube.AttrRestarts: inventory.
			Number(1617)})
	s.SetModel(tm.m)
	got := askQuestion(t, s, "since when is api down")
	wantAnswer(t, got, "1617 restarts since its pod was created at "+
		"15:00 on Wed 23 Dec")
	if strings.Contains(got.Answer, "tarted 14:20") {
		t.Errorf("names the last restart as the start: %q", got.Answer)
	}
}

func TestAskShowsErrorTexts(t *testing.T) {
	s := askServer(t, rulesOnly())
	for _, q := range []string{"show me the errors",
		"show the errors of api", "list error messages for api?"} {
		if got := askQuestion(t, s, q); got.Kind != "logs" ||
			!strings.Contains(got.Answer, "PAYMENT_URL must be set") {
			t.Errorf("%q: %s %q", q, got.Kind, got.Answer)
		}
	}
	got := askQuestion(t, s, "show me the error rate")
	if got.Kind == "logs" {
		t.Errorf("a rate is not an error text: %q", got.Answer)
	}
}
