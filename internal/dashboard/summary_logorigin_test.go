package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// originModel is a root Deployment "api" and a dependent Deployment
// "web", each with one pod and one container "app" with the given
// attributes, and the incident rooted at api that holds web's
// container.
func originModel(
	t *testing.T, api, web map[string]inventory.Value,
) (*testModel, incident.Incident) {
	tm := newTestModel(t)
	for _, w := range []struct {
		name  string
		attrs map[string]inventory.Value
	}{{"api", api}, {"web", web}} {
		root := inventory.CoreID(kube.KindDeployment, "shop", w.name)
		pod := inventory.CoreID(kube.KindPod, "shop", w.name+"-1")
		tm.observe(root, nil)
		tm.observe(pod, nil)
		tm.relate(pod, inventory.OwnedBy, root)
		tm.container(pod, "app", w.attrs)
	}
	p := testIncident("o1", "shop", 0)
	p.Root = inventory.CoreID(kube.KindDeployment, "shop", "api")
	f := detection.Finding{Reason: "CrashLoopBackOff",
		Entity: kube.ContainerID("shop", "web-1", "app")}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	return tm, p
}

func ran(line string) map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrState:         inventory.Text("running"),
		kube.AttrRestarts:      inventory.Number(3),
		kube.AttrLastErrorLine: inventory.Text(line)}
}

func pulling() map[string]inventory.Value {
	return map[string]inventory.Value{
		kube.AttrState:       inventory.Text("waiting"),
		kube.AttrStateReason: inventory.Text("ImagePullBackOff")}
}

func originDetail(
	tm *testModel, p incident.Incident, lines ...string,
) *IncidentDetail {
	d := &IncidentDetail{CapturedLogLines: lines}
	d.logs = logOriginOf(tm.m, p)
	return d
}

// The root's own error wins over a newer line of a workload that
// fails because of it, and the newer line says whose logs it is from.
func TestLogProofPrefersTheRootsOwnPod(t *testing.T) {
	tm, p := originModel(t, ran("FATAL could not read /etc/api.yaml"),
		ran("dial tcp 10.0.0.9:8080: connect: connection refused"))
	d := originDetail(tm, p, "FATAL could not read /etc/api.yaml",
		"dial tcp 10.0.0.9:8080: connect: connection refused")

	own := logProof(d)
	require.Len(t, own, 1)
	assert.Equal(t, "FATAL could not read /etc/api.yaml", own[0].Detail)
	assert.Equal(t, lastErrorText, own[0].Text)
	other := otherLogProof(d)
	require.Len(t, other, 1)
	assert.Equal(t, "Last error in the logs of deployment web",
		other[0].Text)
	assert.Equal(t, "deployment web", other[0].Of)
	assert.Equal(t, "FATAL could not read /etc/api.yaml",
		proofOf(d)[0].Detail)
}

// A root whose pod never started has no logs: every line comes from
// the one other workload that ran, and the page says so.
func TestLogProofNamesTheWorkloadWhenTheRootNeverRan(t *testing.T) {
	tm, p := originModel(t, pulling(), ran("wget: bad address"))
	d := originDetail(tm, p, "attempt 6 failed, retrying in 10s")

	assert.Empty(t, logProof(d))
	other := otherLogProof(d)
	require.Len(t, other, 1)
	assert.Equal(t, "Last error in the logs of deployment web",
		other[0].Text)
	assert.Equal(t, "attempt 6 failed, retrying in 10s", other[0].Detail)
}

// While the root's own pod could have logged a line the inventory
// does not place, the line stays the root's.
func TestLogProofKeepsUnplacedLinesWhileTheRootRan(t *testing.T) {
	tm, p := originModel(t, ran(""), ran(""))
	d := originDetail(tm, p, "error: cannot open db")

	require.Len(t, logProof(d), 1)
	assert.Empty(t, otherLogProof(d))
}

// Without a model nothing is placed: the lines are plain proof.
func TestLogProofWithoutAModelPlacesNothing(t *testing.T) {
	d := &IncidentDetail{CapturedLogLines: []string{"error: x failed"}}

	require.Len(t, logProof(d), 1)
	assert.Empty(t, otherLogProof(d))
}

// A root that runs no pods (a Service, a node) gets no origin.
func TestLogOriginIsNilForARootWithoutPods(t *testing.T) {
	tm, p := originModel(t, ran(""), ran(""))
	p.Root = inventory.CoreID(kube.KindService, "shop", "api")

	assert.Nil(t, logOriginOf(tm.m, p))
}

func TestElsewhereOfNamesOneWorkloadOrSeveral(t *testing.T) {
	assert.Empty(t, elsewhereOf(map[string]bool{"": true,
		"deployment a": true}), "the root's own could have logged")
	assert.Empty(t, elsewhereOf(map[string]bool{"": false,
		"deployment a": false}), "nothing ran")
	assert.Equal(t, "deployment a", elsewhereOf(map[string]bool{
		"": false, "deployment a": true, "deployment b": false}))
	assert.Equal(t, otherWorkloads, elsewhereOf(map[string]bool{
		"deployment a": true, "deployment b": true}))
}

// The list row quotes no line of another workload's logs: under the
// root's title it would read as the root's own error. The page keeps
// it as proof, with its source.
func TestRowLogLineSkipsAnotherWorkloadsLine(t *testing.T) {
	tm, p := originModel(t, pulling(), ran("wget: bad address"))
	p.Facts = []string{"attempt 6 failed, retrying in 10s"}
	s := contextServer(tm.m, false, p)

	row := listOf(t, s, "/api/incidents?status=all").Incidents[0]
	page := detailOf(t, s, "o1")

	assert.Empty(t, row.LogLine)
	require.NotEmpty(t, page.Summary.Proof)
	assert.Contains(t, page.Summary.Proof, SummaryProof{Kind: "log",
		Text:   "Last error in the logs of deployment web",
		Detail: "attempt 6 failed, retrying in 10s",
		Of:     "deployment web"})
}

// The row keeps a line of the root's own logs.
func TestRowLogLineKeepsTheRootsOwnLine(t *testing.T) {
	tm, p := originModel(t, ran("FATAL bad config"), ran(""))
	p.Facts = []string{"FATAL bad config"}
	s := contextServer(tm.m, false, p)

	row := listOf(t, s, "/api/incidents?status=all").Incidents[0]

	assert.Equal(t, "FATAL bad config", row.LogLine)
}
