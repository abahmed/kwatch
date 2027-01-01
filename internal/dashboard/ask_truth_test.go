package dashboard

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAskCountsTheClusterAsItIs(t *testing.T) {
	tm := askModel(t)
	num := func(n float64) inventory.Value { return inventory.Number(n) }
	tm.observe(inventory.CoreID(kube.KindDaemonSet, "shop", "mover"),
		map[string]inventory.Value{kube.AttrReadyReplicas: num(1),
			kube.AttrDesiredReplicas: num(3)})
	tm.observe(kube.APIServer, map[string]inventory.Value{
		kube.AttrServerVersion: inventory.Text("v1.37.0")})
	node := inventory.CoreID(kube.KindNode, "", "node-1")
	tm.observe(node, map[string]inventory.Value{
		kube.ConditionKey("Ready"): inventory.Text("True")})
	tm.observe(inventory.CoreID(kube.KindContainer, "shop", "web-1-x/app"),
		map[string]inventory.Value{kube.AttrMemoryLimit: num(1 << 20),
			kube.AttrRestarts: num(7)})
	tm.observe(inventory.CoreID(kube.KindNetworkPolicy, "shop", "closed"),
		map[string]inventory.Value{
			kube.AttrSelector: inventory.Text("app=web")})
	for _, c := range []struct{ kind, q, want string }{
		{"state", "how many replicas does mover have", "1 of 3 replicas ready"},
		{"state", "what is running on this cluster", "shop/mover (1 of 3 ready)"},
		{"problems", "is the node healthy", "Node node-1 is ready"},
		{"problems", "which pods restart the most",
			"Most restarts: shop/web-1-x/app 7"},
		{"state", "what kubernetes version is this", "Kubernetes v1.37.0"},
		{"state", "which workloads have no limits",
			"3 of 4 running workloads in the cluster have no memory limit"},
		{"state", "which workloads have no network policy",
			"have no network policy: data/cache, shop/api, shop/payments-api."},
	} {
		s := askServer(t, sure(c.kind))
		s.SetModel(tm.m)
		if got := askQuestion(t, s, c.q); !strings.Contains(got.Answer, c.want) {
			t.Errorf("%q: %q, want %q", c.q, got.Answer, c.want)
		}
	}
}

func TestAskFindsAConfigMapByName(t *testing.T) {
	s := linkedServer(t, "impact")
	tm := askModel(t)
	config := inventory.CoreID(kube.KindConfigMap, "shop", "web-config")
	tm.observe(config, map[string]inventory.Value{
		kube.AttrKeys: inventory.Text("HOST,PORT")})
	tm.relate(inventory.CoreID(kube.KindPod, "shop", "web-1-x"),
		inventory.References, config)
	s.SetModel(tm.m)
	wantAnswer(t, askQuestion(t, s, "who uses web-config"),
		"shop/web-config is used by deployment shop/web.")
	wantAnswer(t, askWith(t, s, "state", "what is in web-config"),
		"holds the keys HOST; PORT")
}

func TestAskOffersTheRestBesideAnUncertainRule(t *testing.T) {
	r := sure("state")
	r.kind.Lead, r.kind.Next, r.kind.Third = .55, "metrics", "problems"
	s := linkedServer(t, "state")
	s.SetQuestions(r)
	got := askQuestion(t, s, "what does web depend on")
	wantAnswer(t, got, "calls service data/cache")
	if len(got.Choices) != 2 || got.Choices[0].Kind != "metrics" {
		t.Errorf("got %+v", got.Choices)
	}
}

func TestAskGoesOnPastAnUnknownName(t *testing.T) {
	for _, c := range []struct{ kind, q, want, not string }{
		{"problems", "worker-7 not responding",
			"named worker-7. In the whole cluster: api in shop keeps", ""},
		{"problems", "helm release in pending-upgrade", "api in shop keeps",
			"finds no"},
		{"other", "drain worker-7 is it safe", "", "finds no"},
		{"problems", "tell a non-technical manager what is down",
			"api in shop keeps crashing since", "finds no"},
		{"state", "which image does billing-worker run",
			"named billing-worker.", "whole cluster"},
	} {
		got := askQuestion(t, askServer(t, sure(c.kind)), c.q).Answer
		if !strings.Contains(got, c.want) ||
			c.not != "" && strings.Contains(got, c.not) {
			t.Errorf("%q: %q", c.q, got)
		}
	}
}

func TestAskKeepsTheReadingWithoutAWorkload(t *testing.T) {
	r := sure("state")
	r.kind.Lead, r.kind.Next, r.kind.Also = .6, "problems", "problems"
	s := askServer(t, r)
	wantAnswer(t, askQuestion(t, s, "is my deploy finished"),
		"Latest release: deployment shop/api at 10:00 today")
	got := askQuestion(t, s, "which pods sat over there")
	wantAnswer(t, got, "4 workloads in the cluster")
	if len(got.Choices) == 0 || got.Choices[0].Kind != "problems" {
		t.Errorf("got %+v", got.Choices)
	}
}

func TestAskKeepsToTheKindNamed(t *testing.T) {
	list := []incident.Incident{
		{ID: "a", Root: inventory.CoreID(kube.KindDeployment, "shop", "api")},
		{ID: "b", Root: inventory.CoreID(kube.KindHelmRelease, "shop", "x")}}
	for text, want := range map[string]string{
		"helm release stuck, what now": "b",
		"is a node down":               "a",
		"what is broken":               "a",
	} {
		if got := (asked{text: text}).ofNamedKind(list); got[0].ID != want {
			t.Errorf("%q: %s first, want %s", text, got[0].ID, want)
		}
	}
}

func TestAskSaysWhatTheFixRepairs(t *testing.T) {
	s := askServer(t, sure("fix"))
	wantAnswer(t, askQuestion(t, s, "how do I fix it"),
		"For deployment shop/api: Put PAYMENT_URL back")
	got := askQuestion(t, s, "how do I fix api").Answer
	if strings.HasPrefix(got, "For ") {
		t.Errorf("the name was asked, yet repeated: %q", got)
	}
}

func TestAskStartsAnUnexplainedFixWithALook(t *testing.T) {
	s := askServer(t, sure("fix"))
	items := askIncidents()[:1]
	items[0].Root = inventory.CoreID(kube.KindHelmRelease, "shop", "store")
	items[0].Cause = nil
	items[0].Steps = []incident.FixStep{{Text: "See its revisions",
		Command: "helm history store -n shop"}}
	s.SetIncidents(&fakeIncidents{items: items})
	got := askQuestion(t, s, "how do I fix it")
	wantAnswer(t, got, "For Helm release shop/store: kwatch does not know "+
		"the cause yet, so start by looking. Read the error Helm recorded.")
	if got.Command != "helm status store -n shop" {
		t.Errorf("command %q", got.Command)
	}
}

func TestAskTellsSettingsWithoutTheSecrets(t *testing.T) {
	s := askServer(t, sure("state"))
	for q, refused := range map[string]bool{
		"show the settings of web without the secret values": false,
		"show me the password of web":                        true,
	} {
		got := askQuestion(t, s, q).Answer
		if strings.Contains(got, "never reads the value") != refused {
			t.Errorf("%q: %q, refused %t", q, got, refused)
		}
	}
}

func TestAskTellsAWordFromANamespace(t *testing.T) {
	n := askNames{spaces: map[string]string{"data": "data"},
		workloads: map[string][]inventory.EntityID{}}
	for text, want := range map[string]string{
		"it is slow, what does the data say": "",
		"is the data namespace ok":           "data",
		"what is broken in data":             "data",
	} {
		got, _ := n.subjectOf(text, func(string) bool { return true })
		if got.namespace != want {
			t.Errorf("%q: namespace %q, want %q", text, got.namespace, want)
		}
	}
}

func TestAskSpeaksOfTheThingNamed(t *testing.T) {
	for _, c := range []struct{ kind, q, want string }{
		{"problems", "why is nothing scheduled", "No pod is pending now. api"},
		{"problems", "web is slow for everyone",
			"kwatch does not read response times. "},
		{"state", "who should i wake up for web",
			"shop/web has no owner set"},
		{"problems", "did the nightly backup of web succeed",
			"kwatch sees no CronJob or Job in namespace shop."},
		{"changes", "did somebody scale web to zero",
			"shop/web is set to "},
		{"impact", "what is using network egress",
			"kwatch does not read network traffic."},
	} {
		got := askQuestion(t, askServer(t, sure(c.kind)), c.q).Answer
		if !strings.HasPrefix(got, c.want) {
			t.Errorf("%q: %q, want %q", c.q, got, c.want)
		}
	}
}

func TestAskTellsKwatchTheListenerFromTheWorkload(t *testing.T) {
	id := func(name string) []inventory.EntityID {
		return []inventory.EntityID{
			inventory.CoreID(kube.KindDeployment, "shop", name)}
	}
	n := askNames{spaces: map[string]string{},
		workloads: map[string][]inventory.EntityID{
			"kwatch": id("kwatch"), "web": id("web")}}
	for text, want := range map[string]string{
		"can kwatch tell me who restarted web": "web",
		"kwatch says everything is fine":       "",
		"memory of kwatch":                     "kwatch",
		"is kwatch ok":                         "kwatch",
	} {
		got, _ := n.subjectOf(text, func(string) bool { return true })
		if got.name != want {
			t.Errorf("%q: name %q, want %q", text, got.name, want)
		}
	}
}

func TestAskTellsTheUseWhenItIsSlow(t *testing.T) {
	got := askQuestion(t, askServer(t, sure("metrics")),
		"the cluster feels slow, what is eating cpu").Answer
	if strings.Contains(got, "response times") {
		t.Errorf("got %q", got)
	}
}

func TestAskLooksForTheSymptom(t *testing.T) {
	for _, c := range []struct{ kind, q, want string }{
		{"problems", "disk full alert, which one",
			"No open problem mentions a full disk. api in shop"},
		{"problems", "is it a dns problem", "No open problem mentions DNS. "},
		{"problems", "web cant connect to its database",
			"No open problem of shop/web mentions a refused or failed"},
		{"problems", "a pod crashes, the env var is missing", "api in shop"},
		{"problems", "did any pod get oom killed",
			"No container's last run was killed for running out of memory."},
		{"state", "does kwatch keep my logs and for how long",
			"kwatch keeps issues and releases for 7 days"},
		{"fix", "i deleted a configmap, can it be restored",
			"kwatch keeps no copy of an object"},
		{"problems", "why do my probes keep failing with timeout",
			"No open problem mentions a probe."},
		{"problems", "web 401 spike, cause", "No open problem of shop/web " +
			"mentions an HTTP error."},
		{"problems", "its 3am and i got paged, what is on fire",
			"api in shop keeps crashing"},
		{"problems", "should I worry about 3 restarts", "api in shop"},
		{"metrics", "which node is running out of disk",
			"kwatch does not measure disk use"},
		{"fix", "restore web to yesterday please",
			"kwatch changes nothing in the cluster"},
		{"other", "do you restart pods automatically", "No. kwatch only"},
		{"state", "current vs target in the autoscaler",
			"kwatch sees no autoscaler in the cluster."},
		{"other", "what can you not do for me",
			"kwatch changes nothing in the cluster."},
		{"problems", "what is down, in plain words",
			"In plain words: api in shop keeps crashing since "},
	} {
		got := askQuestion(t, askServer(t, sure(c.kind)), c.q)
		if !strings.HasPrefix(got.Answer, c.want) {
			t.Errorf("%q: %q, want %q", c.q, got.Answer, c.want)
		}
	}
}
