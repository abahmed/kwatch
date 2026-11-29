package dashboard

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// whyIncident is an issue whose cause is a service failing three
// objects: the engine's own words are internal, the page's are plain.
func whyIncident(id string) incident.Incident {
	p := testIncident(id, "shop", 0)
	db := inventory.EntityID{Kind: "service", Namespace: "shop",
		Name: "db"}
	p.Cause = &rootcause.CauseRecord{Root: db,
		Summary: "service db explains 3 failures", Score: 0.9}
	p.Members = map[detection.Key]detection.Finding{}
	for _, r := range []string{"a", "b", "c"} {
		p.Members[detection.Key{Entity: p.Root, Reason: r}] =
			detection.Finding{Entity: p.Root}
	}
	return p
}

func listOf(t *testing.T, s *Server, path string) ListResponse {
	t.Helper()
	w := get(t, s, path)
	require.Equal(t, http.StatusOK, w.Code)
	var out ListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out
}

func TestListWhyIsThePagesPlainWhy(t *testing.T) {
	p := whyIncident("w1")
	s := newTestServer(p, testIncident("w2", "shop", 0))

	got := listOf(t, s, "/api/incidents?status=all")

	require.Len(t, got.Incidents, 2)
	byID := map[string]IncidentListItem{}
	for _, it := range got.Incidents {
		byID[it.ID] = it
	}
	page := detailOf(t, s, "w1")
	assert.Equal(t, page.Summary.Why.Text, byID["w1"].Why)
	assert.Equal(t, "The service db is the common cause of 3 failing "+
		"objects.", byID["w1"].Why)
	assert.NotContains(t, byID["w1"].Why, "explains")
	// No cause, no why: never the internal text instead.
	assert.Empty(t, byID["w2"].Why)
}

func TestListWhyIsBoundedAndTheItemStillFits(t *testing.T) {
	long := "x"
	for len(long) < 600 {
		long += " word"
	}
	assert.Equal(t, maxListWhy, len([]rune(shortWhy(long, "t"))))
	assert.Empty(t, shortWhy("Same title", "Same title"))

	item := IncidentListItem{ID: "x", Why: long, RootCause: long,
		Title: long}
	assert.LessOrEqual(t, itemBytes(fitItem(item)), maxListItemBytes)
}

// selfIncident is app-w1 failing on its own, its cause blaming it:
// the why quotes its logs (Facts), else, on the issue page only, how
// its container last stopped.
func selfIncident(facts ...string) incident.Incident {
	p := testIncident("w1", "shop", 0)
	p.Cause = &rootcause.CauseRecord{Root: p.Root, Score: 0.9,
		Summary: "app-w1 fails on its own"}
	f := detection.Finding{Entity: p.Root, Reason: "CrashLoopBackOff"}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	p.Facts = facts
	return p
}

// Opening an issue page changes no list row: the page's why (here
// from the container's last exit, which the list does not read) never
// replaces the list's, so the row's rev and the list's ETag stay for
// every reader.
func TestListWhyStaysWhenThePageIsOpened(t *testing.T) {
	tm := newTestModel(t)
	p := selfIncident()
	pod := inventory.CoreID(kube.KindPod, "shop", "app-w1-1")
	tm.observe(p.Root, nil)
	tm.observe(pod, nil)
	tm.relate(pod, inventory.OwnedBy, p.Root)
	tm.container(pod, "app", map[string]inventory.Value{
		kube.AttrRestarts:     inventory.Number(4),
		kube.AttrLastReason:   inventory.Text("Error"),
		kube.AttrLastExitCode: inventory.Number(1)})
	s := contextServer(tm.m, false, p)
	path := "/api/incidents?status=all"
	before, tag := listOf(t, s, path), get(t, s, path).Header().Get("ETag")

	page := detailOf(t, s, "w1")

	require.Contains(t, page.Summary.Why.Text, "last stopped")
	after := listOf(t, s, path)
	assert.Equal(t, before.Incidents[0].Why, after.Incidents[0].Why)
	assert.Equal(t, before.Incidents[0].Rev, after.Incidents[0].Rev)
	assert.Equal(t, tag, get(t, s, path).Header().Get("ETag"))
}

// The cached why follows what it is worked out from even when the row
// does not show it: new log lines give a new why at the same row rev.
func TestListWhyFollowsTheLogLines(t *testing.T) {
	p := selfIncident("error: cannot open /data/a.db")
	src := &fakeIncidents{items: []incident.Incident{p}}
	s := newTestServer()
	s.SetIncidents(src)
	path := "/api/incidents?status=all"
	first := listOf(t, s, path).Incidents[0]
	require.Contains(t, first.Why, "a.db")

	src.mu.Lock()
	src.items[0].Facts = []string{"error: cannot open /data/b.db"}
	src.mu.Unlock()
	src.publish()

	got := listOf(t, s, path).Incidents[0]
	assert.Contains(t, got.Why, "b.db")
	assert.Equal(t, listItem(p, s.texts.redact).Rev,
		listItem(src.items[0], s.texts.redact).Rev,
		"the row without its why is the same")
}

func TestOverviewRowsCarryTheWhy(t *testing.T) {
	s := newTestServer(whyIncident("w1"))

	w := getPart(t, s, "/api/overview", "lookFirst")

	var look []OverviewIssue
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &look))
	require.Len(t, look, 1)
	assert.Contains(t, look[0].Why, "common cause of 3 failing")
}

// BenchmarkListPageWithWhy measures a full page of 100 rows read
// twice: the second read takes every why from the cache.
func BenchmarkListPageWithWhy(b *testing.B) {
	items := make([]incident.Incident, 0, 2000)
	for i := range 2000 {
		items = append(items, whyIncident(fmt.Sprintf("b%04d", i)))
	}
	s := newTestServer(items...)
	v := s.view()
	req := listRequest{sort: "severity", page: 1, pageSize: 100,
		filter: filter{}}
	b.Run("without why", func(b *testing.B) {
		for range b.N {
			buildList(req, items, testEpoch, s.texts.redact)
		}
	})
	req.why = func(id, rev string) string { return s.whyFor(v, id, rev) }
	b.Run("with why", func(b *testing.B) {
		for range b.N {
			buildList(req, items, testEpoch, s.texts.redact)
		}
	})
}
