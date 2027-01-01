package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// nodeCauseIncident blames node n3 for the pods it cannot set up, with
// the members given.
func nodeCauseIncident(ids ...inventory.EntityID) *Incident {
	node := inventory.CoreID(kube.KindNode, "", "n3")
	p := &Incident{ID: "inc-n3", Root: node, State: Open,
		Cause: &rootcause.CauseRecord{Root: node,
			Rule: explain.RuleNodeCannotStartPods},
		Members: map[detection.Key]detection.Finding{}}
	for _, id := range ids {
		f := sig(id, "Failing", detection.Warning)
		p.Members[f.Key()] = f
	}
	return p
}

// A node stays the cause only while a failing member is the node or
// runs on it: an autoscaler that reads no metrics, left after the pods
// recovered, is no evidence of the node.
func TestNodeCauseNeedsAMemberOnTheNode(t *testing.T) {
	r := newRig(t, Config{})
	r.m.model = r.model
	node := inventory.CoreID(kube.KindNode, "", "n3")
	pod := entity(kube.KindPod, "app-a-1")
	container := entity(kube.KindContainer, "app-a-1.app")
	r.relate(pod, inventory.RunsOn, node)
	r.relate(container, inventory.PartOf, pod)

	p := nodeCauseIncident(entity(kube.KindHPA, "app-a"))
	assert.True(t, r.m.nodeCauseUnsupported(p))

	p = nodeCauseIncident(entity(kube.KindHPA, "app-a"), container)
	assert.False(t, r.m.nodeCauseUnsupported(p))
}

// A failure that keeps pointing away from the incident it flipped back
// to is let go after outliveAfter; a look that places it there with a
// cause starts the count over.
func TestLapsedFailuresLeaveTheIncidentTheyFlippedBackTo(t *testing.T) {
	r := newRig(t, Config{})
	r.m.model = r.model
	pod := entity(kube.KindPod, "app-a-1")
	p := nodeCauseIncident(pod)
	where := placement{root: entity(kube.KindDeployment, "app-a")}

	got := r.m.stayUnlessLapsed(at(0), p, pod, where)
	assert.Equal(t, p.Root, got.root, "a fresh lapse stays")
	got = r.m.stayUnlessLapsed(at(outliveAfter-time.Second), p, pod, where)
	assert.Equal(t, p.Root, got.root)
	got = r.m.stayUnlessLapsed(at(outliveAfter), p, pod, where)
	assert.Equal(t, where.root, got.root, "a lasting lapse leaves")

	r.m.keepToldCause(at(outliveAfter), p, pod,
		placement{root: p.Root, cause: p.Cause})
	got = r.m.stayUnlessLapsed(at(outliveAfter+time.Minute), p, pod, where)
	assert.Equal(t, p.Root, got.root, "naming the cause starts over")
}

// The count is the failure's own, and the told root failing does not
// stop it: a workload that failed because its database was down, and
// now fails for its own reason while the database is still down, leaves
// the database's incident once its looks point away for outliveAfter. A
// failure whose looks flip back and forth stays.
func TestLapseIsPerFailureWhateverTheRootDoes(t *testing.T) {
	r := newRig(t, Config{})
	r.m.model = r.model
	db := entity(kube.KindDeployment, "db")
	appA, appB := entity(kube.KindPod, "app-a-1"),
		entity(kube.KindPod, "app-b-1")
	p := &Incident{ID: "inc-db", Root: db, State: Open,
		Cause:   &rootcause.CauseRecord{Root: db, Rule: "dependency"},
		Members: map[detection.Key]detection.Finding{}}
	for _, id := range []inventory.EntityID{db, appA, appB} {
		f := sig(id, "Failing", detection.Warning)
		p.Members[f.Key()] = f
	}
	require.True(t, r.m.toldRootFails(p, inventory.EntityID{}))
	away := placement{root: entity(kube.KindDeployment, "app")}
	named := placement{root: db, cause: p.Cause}

	for now := time.Duration(0); now <= 30*time.Minute; now += 4 *
		time.Minute {
		r.m.stayUnlessLapsed(at(now), p, appA, away)
		if now%(8*time.Minute) == 0 {
			r.m.keepToldCause(at(now), p, appB, named)
		} else {
			r.m.stayUnlessLapsed(at(now), p, appB, away)
		}
	}

	got := r.m.stayUnlessLapsed(at(31*time.Minute), p, appA, away)
	assert.Equal(t, away.root, got.root, "app-a points away steadily")
	got = r.m.stayUnlessLapsed(at(31*time.Minute), p, appB, away)
	assert.Equal(t, db, got.root, "app-b flips back and forth")
}
