package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// linkedServer has web call the cache through its Service.
func linkedServer(t *testing.T, kind string) *Server {
	s := askServer(t, sure(kind))
	tm := askModel(t)
	service := inventory.CoreID(kube.KindService, "data", "cache")
	web := inventory.CoreID(kube.KindPod, "shop", "web-1-x")
	tm.observe(service, map[string]inventory.Value{
		kube.AttrSelector: inventory.Text("app=cache")})
	tm.relate(web, inventory.Calls, service)
	// The cache names its own Service, which is no need of it.
	tm.relate(inventory.CoreID(kube.KindPod, "data", "cache-1-x"),
		inventory.Calls, service)
	tm.relate(web, inventory.References,
		inventory.CoreID(kube.KindConfigMap, "shop", "web-config"))
	tm.relate(web, inventory.RunsOn,
		inventory.CoreID(kube.KindNode, "", "node-1"))
	tm.observe(inventory.CoreID(kube.KindDeployment, "shop", "web"),
		map[string]inventory.Value{
			kube.AttrReplicas:        inventory.Number(2),
			kube.AttrReadyReplicas:   inventory.Number(2),
			kube.AttrUpdatedReplicas: inventory.Number(1),
			kube.AttrTemplateEnv:     inventory.Text("* CACHE_HOST NEW_CART")})
	tm.observe(inventory.CoreID(kube.KindContainer, "shop", "web-1-x/app"),
		map[string]inventory.Value{
			kube.AttrContainerPorts: inventory.Text("8080,9090")})
	s.SetModel(tm.m)
	return s
}

func TestAskSaysWhoUsesWhat(t *testing.T) {
	s := linkedServer(t, "problems")
	for q, want := range map[string]string{
		"is it safe to delete cache?":         "used by deployment",
		"i want to remove cache, what breaks": "used by deployment",
		"delete cache":                        "only reads the cluster",
		"users see errors on web":             "shop/web is healthy",
		"did my web fix work":                 "Nothing is open now",
		"web ok to leave?":                    "shop/web",
		"explain web setup":                   "2 of 2 replicas ready",
		"who uses cache": "data/cache is used by " +
			"deployment shop/web.",
		"which services depend on cache?": "data/cache is used " +
			"by deployment shop/web.",
		"what does web depend on": "shop/web calls service data/cache; " +
			"reads configmap shop/web-config.",
		"web dependencies":    "shop/web calls service data/cache",
		"who is using web":    "No workload names shop/web in the settings",
		"what does cache use": "name nothing that data/cache uses.",
	} {
		if got := askWith(t, s, "problems", q); !strings.Contains(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
	for _, q := range []string{"how much memory does web use",
		"why does web need restarts", "which image does web use"} {
		if got := askWith(t, s, "problems", q); strings.Contains(got.Answer,
			"calls service") {
			t.Errorf("%q read as a link: %q", q, got.Answer)
		}
	}
}

func TestAskSaysWhoUsesItAndHowItIs(t *testing.T) {
	wantAnswer(t, askQuestion(t, linkedServer(t, "impact"),
		"which services use cache and are they healthy"),
		"used by deployment shop/web", "No problem is open for data/cache")
}

func TestAskImpactOfAHealthyWorkloadNamesItsUsers(t *testing.T) {
	got := askQuestion(t, linkedServer(t, "impact"),
		"impact if cache goes away")
	want := "No problem is open for data/cache. Nothing is affected. " +
		"data/cache is used by deployment shop/web."
	if got.Answer != want {
		t.Errorf("%q, want %q", got.Answer, want)
	}
}

func TestAskSaysTheSettingNamed(t *testing.T) {
	s := linkedServer(t, "state")
	for q, want := range map[string]string{
		"what port does web listen on": "ports 8080, 9090 (container app)",
		"which node is web on":         "runs on node-1",
		"env variables of web": "sets CACHE_HOST, NEW_CART " +
			"(kwatch does not read the values)",
		"is web autoscaled": "no autoscaler",
		"status of web":     "2 of 2 replicas ready",
	} {
		if got := askQuestion(t, s, q); !strings.Contains(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
}

func TestAskErrorsOfAWorkloadAreOneFact(t *testing.T) {
	s := liveServer(t, "state", "web", map[string]inventory.Value{
		kube.AttrState: inventory.Text("running")},
		logRun{lines: []string{"GET / 200", "ERROR db timeout"}}, logRun{})
	s.SetQuestions(rulesOnly())
	got := askQuestion(t, s, "show me recent errors on web")
	wantAnswer(t, got, "Last errors of container app")
	if len(got.Lines) != 1 || strings.Contains(got.Answer, "No problem") {
		t.Errorf("lines %q", got.Lines)
	}
	got = askQuestion(t, askServer(t, rulesOnly()),
		"show me recent errors on api")
	wantAnswer(t, got, "PAYMENT_URL must be set")
	if strings.Contains(got.Answer, "keeps crashing") {
		t.Errorf("tells the problem too: %q", got.Answer)
	}
}

func TestAskRefusesAnOrderWithoutAnUnrelatedFix(t *testing.T) {
	got := askQuestion(t, askServer(t, rulesOnly()), "clean up old pods")
	if got.Answer != "kwatch only reads the cluster, so it can't do that "+
		"for you." || got.Command != "" || len(got.Links) > 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAskSaysWhatRuns(t *testing.T) {
	s := askServer(t, rulesOnly())
	wantAnswer(t, askQuestion(t, s, "list all the deployments"),
		"4 workloads in the cluster, 1 without all replicas: "+
			"shop/api (1 of 3 ready), data/cache")
	wantAnswer(t, askQuestion(t, s, "what's running in data?"),
		"1 workload in namespace data, all replicas ready: data/cache.")
}

func TestAskAnswersAReleaseQuestionWithOneFact(t *testing.T) {
	s := askServer(t, fixedReader{question.Kind{Name: "state",
		Next: "changes", Lead: .2}})
	got := askQuestion(t, s, "did the api rollout finish?")
	wantAnswer(t, got, "deployment shop/api: 1 of 3 replicas ready")
	if strings.Contains(got.Answer, "Do you want") ||
		strings.Contains(got.Answer, "keeps crashing") {
		t.Errorf("not one fact: %q", got.Answer)
	}
}

func TestAskReadsPlainWordings(t *testing.T) {
	s := linkedServer(t, "changes")
	for q, want := range map[string]string{
		"web updated everywhere?": "1 of 2 replicas run the " +
			"newest release",
		"did the update reach all pods of web": "1 of 2 replicas run the " +
			"newest release",
		"web moved to another node": "runs on node-1",
		"night report please": "payments-api in shop ran " +
			"out of memory",
		"how is web doing today?":          "no issue for shop/web today",
		"how do i take web offline":        "only reads the cluster",
		"rerun web job":                    "only reads the cluster",
		"which services are hitting cache": "used by deployment",
		"installed stuff":                  "workloads in the cluster",
		"restart the crashed api":          "Put PAYMENT_URL back",
		"show all updates of web":          "Latest release",
	} {
		if got := askWith(t, s, "changes", q); !strings.Contains(got.Answer, want) {
			t.Errorf("%q: %q, want %q", q, got.Answer, want)
		}
	}
}

func TestAskTellsTheLikeliestWhenUnclear(t *testing.T) {
	s := askServer(t, fixedReader{question.Kind{Name: "impact",
		Next: "problems", Lead: .1}})
	if got := askQuestion(t, s, "can i trust web"); got.Kind !=
		"impact" || !got.Sure || len(got.Choices) != 2 ||
		got.Choices[0].Kind != "problems" {
		t.Errorf("got %+v", got)
	}
	s = askServer(t, sure("problems"))
	wantAnswer(t, askQuestion(t, s, "why does api crash and can you fix it?"),
		"api in shop keeps crashing", "Put PAYMENT_URL back")
}
