package dashboard

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func knownNames(names ...string) askNames {
	n := askNames{workloads: map[string][]inventory.EntityID{},
		spaces: map[string]string{"shop": "shop"}}
	for _, name := range names {
		n.workloads[name] = []inventory.EntityID{{Kind: kube.KindDeployment,
			Namespace: "shop", Name: name}}
	}
	return n
}

func TestAPartOfANameIsTheName(t *testing.T) {
	n := knownNames("payments-api", "payments-worker", "checkout-api",
		"redis-main", "nightly-db", "nightly-db-2871",
		"argo-repo-server", "a-metrics", "metrics-main")
	for _, c := range []struct {
		q, name, unknown string
		choices          []string
	}{
		{q: "why is checkout crashing", name: "checkout-api"},
		{q: "is chekout ok", name: "checkout-api"},
		{q: "is checkout down in shop", name: "checkout-api"},
		{q: "is redis ok", name: "redis-main"},
		{q: "is nightly ok", name: "nightly-db"},
		{q: "why is payments down",
			choices: []string{"payments-api", "payments-worker"}},
		{q: "is the repo-server ok", name: "argo-repo-server"},
		{q: "status of the metrics service",
			choices: []string{"metrics-main", "a-metrics"}},
		{q: "is mongo ok", unknown: "mongo"},
	} {
		a, _ := n.subjectOf(c.q, sure("").Known)
		if a.name != c.name || a.unknown != c.unknown ||
			!slices.Equal(a.choices, c.choices) {
			t.Errorf("%q: name %q, unknown %q, choices %v", c.q, a.name,
				a.unknown, a.choices)
		}
	}
}

func TestAskOffersTheNamesToPickFrom(t *testing.T) {
	q := asked{subject: askSubject{typed: "pay",
		choices: []string{"pay-api", "pay-web"}}}
	var out AskResponse
	q.whichName("Did payday break Pay?", &out)
	if out.Sure || out.Answer != "Do you mean pay-api or pay-web?" {
		t.Fatalf("answer %q", out.Answer)
	}
	if len(out.Choices) != 2 || out.Choices[1].Text != "pay-web" ||
		out.Choices[1].Question != "Did payday break pay-web?" {
		t.Errorf("choices %+v", out.Choices)
	}
	q.subject.choices = []string{"a-1", "a-2", "a-3", "a-4"}
	out = AskResponse{}
	q.whichName("pay", &out)
	if len(out.Choices) != 3 || out.Answer !=
		"Do you mean a-1, a-2, a-3 or another one? Type its full name." {
		t.Errorf("many: %q %+v", out.Answer, out.Choices)
	}
}
