package dashboard

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
	"github.com/abahmed/kwatch/internal/release"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/status"
)

// askAt is a Tuesday afternoon.
var askAt = time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)

// fixedReader reads every question as kind.
type fixedReader struct{ kind question.Kind }

func (f fixedReader) Clean(text string, _ func(string) string) string {
	return text
}

func (f fixedReader) Kind(string) question.Kind { return f.kind }

func (f fixedReader) Known(w string) bool {
	return slices.Contains([]string{"everything", "anything", "crashing",
		"status", "wrong", "about", "which", "service", "broken",
		"healthy", "fine"}, w)
}

func sure(name string) fixedReader {
	return fixedReader{question.Kind{Name: name, Lead: .9}}
}

// rulesOnly has no reading of its own, so the wording rules decide.
func rulesOnly() fixedReader { return fixedReader{question.Kind{Lead: .9}} }

// askWith asks with the rules alone, then with kind when no rule speaks.
func askWith(t *testing.T, s *Server, kind, q string) AskResponse {
	t.Helper()
	s.SetQuestions(rulesOnly())
	if got := askQuestion(t, s, q); got.Kind != "" {
		return got
	}
	s.SetQuestions(sure(kind))
	return askQuestion(t, s, q)
}

func askIncidents() []incident.Incident {
	deploy := func(ns, name string) inventory.EntityID {
		return inventory.CoreID(kube.KindDeployment, ns, name)
	}
	config := inventory.CoreID(kube.KindConfigMap, "shop", "api-config")
	open := testIncident("inc-api", "shop", 0)
	open.Root, open.Tier = deploy("shop", "api"), incident.Page
	open.Opened = askAt.Add(-40 * time.Minute)
	open.Announced = open.Opened
	open.Problem = "api in shop keeps crashing"
	open.ProblemFull = open.Problem
	open.Cause = &rootcause.CauseRecord{Root: config, Score: .95,
		Summary: "configmap shop/api-config explains the failures",
		Change: &inventory.Change{Entity: config,
			At: askAt.Add(-42 * time.Minute)}}
	open.Facts = []string{"panic: PAYMENT_URL must be set"}
	open.Steps = []incident.FixStep{{Text: "Put PAYMENT_URL back in the " +
		"ConfigMap", Command: "kubectl -n shop edit configmap api-config"}}
	open.Impact = []inventory.EntityID{
		inventory.CoreID(kube.KindService, "shop", "api")}
	open.Members = map[detection.Key]detection.Finding{
		{Entity: deploy("shop", "api"), Reason: "CrashLoop"}: {
			Entity: deploy("shop", "api"), Since: open.Opened}}
	done := func(id, ns, name, problem string, from, took time.Duration,
	) incident.Incident {
		p := testIncident(id, ns, 0)
		p.Root, p.State = deploy(ns, name), incident.Resolved
		p.Opened = askAt.Add(-from)
		p.Announced, p.Resolved = p.Opened, p.Opened.Add(took)
		p.Problem, p.ProblemFull = problem, problem
		return p
	}
	return []incident.Incident{open,
		done("inc-pay", "shop", "payments-api",
			"payments-api in shop ran out of memory", 20*time.Hour,
			12*time.Minute),
		done("inc-web", "shop", "web", "web in shop can't pull its image",
			90*time.Hour, 30*time.Minute)}
}

func askModel(t *testing.T) *testModel {
	tm := newTestModel(t)
	num := func(n float64) inventory.Value { return inventory.Number(n) }
	for _, w := range []struct {
		ns, name    string
		ready, want float64
	}{{"shop", "api", 1, 3}, {"shop", "payments-api", 2, 2},
		{"shop", "web", 2, 2}, {"data", "cache", 1, 1}} {
		id := inventory.CoreID(kube.KindDeployment, w.ns, w.name)
		tm.observe(id, map[string]inventory.Value{
			kube.AttrReplicas: num(w.want), kube.AttrReadyReplicas: num(w.ready)})
		tm.observe(inventory.CoreID(kube.KindNamespace, "", w.ns), nil)
		rs := inventory.CoreID(kube.KindReplicaSet, w.ns, w.name+"-1")
		pod := inventory.CoreID(kube.KindPod, w.ns, w.name+"-1-x")
		box := inventory.CoreID(kube.KindContainer, w.ns, w.name+"-1-x/app")
		tm.observe(rs, nil)
		tm.observe(pod, map[string]inventory.Value{
			kube.AttrLabels: inventory.Text("app=" + w.name)})
		tm.observe(box, map[string]inventory.Value{kube.AttrImage: inventory.
			Text("registry.example.com/shop/" + w.name + ":1.5")})
		tm.relate(rs, inventory.OwnedBy, id)
		tm.relate(pod, inventory.OwnedBy, rs)
		tm.relate(box, inventory.PartOf, pod)
	}
	return tm
}

func askServer(t *testing.T, reader Questions) *Server {
	s := NewServer(Options{Token: testToken, Password: testPassword,
		ChangeHistory: true},
		clock.Func(func() time.Time { return askAt }))
	s.SetIncidents(&fakeIncidents{items: askIncidents()})
	s.SetModel(askModel(t).m)
	s.SetStatus(func() status.Report { return status.Report{At: askAt} })
	s.sources.releases.Store(&releaseBook{book: release.Book{
		Records: []release.Record{
			{ID: "a", Kind: "deployment", Namespace: "shop", Name: "api",
				At: askAt.Add(-5 * time.Hour), Verdict: release.Healthy,
				Images: []release.Image{{Container: "app",
					Before: "registry.example.com/shop/api:1.4",
					After:  "registry.example.com/shop/api:1.5"}}},
			{ID: "b", Kind: "deployment", Namespace: "shop", Name: "web",
				At: askAt.Add(-27 * time.Hour), Verdict: release.Healthy,
				Changed: []string{"environment"}},
		}}})
	if reader != nil {
		s.SetQuestions(reader)
	}
	return s
}

func post(
	s *Server, path, body string, header map[string]string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path,
		strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

func askQuestion(t *testing.T, s *Server, q string) AskResponse {
	t.Helper()
	body, _ := json.Marshal(askRequest{Q: q})
	w := post(s, "/api/ask", string(body), nil)
	if w.Code != http.StatusOK {
		t.Fatalf("%q: %d %s", q, w.Code, w.Body)
	}
	var out AskResponse
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
