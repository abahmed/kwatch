package dashboard

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// nodeHistoryPeers puts the pods of a (shop) and b (service-a) on node n1,
// each issue failing on its pod, then runs story on the model (the
// node's past) and returns b's relation on a's page, "" when b is not
// listed.
func nodeHistoryPeers(
	t *testing.T, resolved bool,
	story func(tm *testModel, node inventory.EntityID,
		pods []inventory.EntityID),
) string {
	t.Helper()
	tm := newTestModel(t)
	node := inventory.CoreID(kube.KindNode, "", "n1")
	tm.observe(node, map[string]inventory.Value{
		kube.AttrReady: inventory.Bool(true)})
	var pods []inventory.EntityID
	issue := func(id, ns string, at time.Time) incident.Incident {
		pod := inventory.CoreID(kube.KindPod, ns, "api-1")
		tm.observe(pod, nil)
		tm.relate(pod, inventory.RunsOn, node)
		pods = append(pods, pod)
		p := failingAt(id, inventory.CoreID(kube.KindDeployment, ns,
			"api"), at)
		f := detection.Finding{Entity: pod, Reason: "CrashLoopBackOff",
			Since: at}
		p.Members[f.Key()] = f
		return p
	}
	a := issue("a", "shop", testEpoch)
	b := issue("b", "service-a", testEpoch.Add(time.Minute))
	if resolved {
		a.State, a.Resolved = incident.Resolved,
			testEpoch.Add(10*time.Minute)
	}
	story(tm, node, pods)
	for _, s := range detailOf(t, contextServer(tm.m, false, a, b),
		"a").SameTime {
		if s.ID == "b" {
			return s.Relation
		}
	}
	return ""
}

func gone(tm *testModel, at time.Time, ids ...inventory.EntityID) {
	for _, id := range ids {
		tm.apply(inventory.Observation{Kind: inventory.Gone, Entity: id,
			At: at})
	}
}

func readyAt(tm *testModel, node inventory.EntityID, up bool,
	at time.Time) {
	tm.apply(inventory.Observation{Kind: inventory.Observed,
		Entity: node, At: at, Attributes: map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(up)}})
}

// A node that went NotReady as the issues started and was removed
// later, its pods with it, is still the node they shared; one removed
// around that time counts with no mark; a healthy node removed hours
// later does not.
func TestDetailSameTimeKeepsADeletedFailingNode(t *testing.T) {
	cases := []struct {
		name  string
		mark  bool
		after time.Duration
		want  string
	}{
		{"NotReady then deleted", true, time.Hour, relationNode},
		{"deleted around then", false, 10 * time.Minute, relationNode},
		{"healthy, deleted later", false, 3 * time.Hour, relationCluster},
	}
	for _, c := range cases {
		got := nodeHistoryPeers(t, false, func(tm *testModel,
			node inventory.EntityID, pods []inventory.EntityID) {
			if c.mark {
				tm.m.MarkHealth(node, true, "NotReady",
					testEpoch.Add(-time.Minute))
			}
			at := testEpoch.Add(c.after)
			gone(tm, at, pods...)
			gone(tm, at.Add(time.Second), node)
		})
		if got != c.want {
			t.Errorf("%s: relation %q, want %q", c.name, got, c.want)
		}
	}
}

// A resolved issue whose node has since recovered still names the
// node it shared while it was NotReady; a node that went NotReady only
// after the issues started does not.
func TestDetailSameTimeKeepsARecoveredNode(t *testing.T) {
	cases := []struct {
		name     string
		down, up time.Duration
		want     string
	}{
		{"recovered since", -5 * time.Minute, 20 * time.Minute,
			relationNode},
		{"failed only later", 2 * time.Hour, 3 * time.Hour,
			relationCluster},
	}
	for _, c := range cases {
		got := nodeHistoryPeers(t, true, func(tm *testModel,
			node inventory.EntityID, _ []inventory.EntityID) {
			readyAt(tm, node, false, testEpoch.Add(c.down))
			readyAt(tm, node, true, testEpoch.Add(c.up))
		})
		if got != c.want {
			t.Errorf("%s: relation %q, want %q", c.name, got, c.want)
		}
	}
	got := nodeHistoryPeers(t, true, func(tm *testModel,
		node inventory.EntityID, _ []inventory.EntityID) {
		tm.m.MarkHealth(node, true, "NotReady", testEpoch)
		tm.m.MarkHealth(node, false, "NotReady", testEpoch.Add(time.Hour))
	})
	if got != relationNode {
		t.Errorf("marked failing then healthy: relation %q", got)
	}
}
