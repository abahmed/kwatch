package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// The Service of a workload's one pod counts from the start, so losing
// its backend is no wider impact and another workload failing is. With
// replicas, or with pods of another workload behind it, it counts once
// it fails.
func TestOwnFrontsCountFromTheStart(t *testing.T) {
	db := inventory.CoreID(kube.KindDeployment, "shop", "db")
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	service := inventory.CoreID(kube.KindService, "shop", "db")
	pod := inventory.CoreID(kube.KindPod, "shop", "db-1")
	for name, tc := range map[string]struct {
		replicas float64
		owner    inventory.EntityID
		start    int
	}{
		"its one pod":      {1, db, 1},
		"several replicas": {3, db, 0},
		"another's pod":    {1, api, 0},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, Config{})
			r.selectPod(service, pod)
			r.relate(pod, inventory.OwnedBy, tc.owner)
			r.setAttrs(db, map[string]inventory.Value{
				kube.AttrReplicas:       inventory.Number(tc.replicas),
				kube.AttrTemplateLabels: inventory.Text("app=api")})
			size := func(impact ...inventory.EntityID) int {
				p := &Incident{Root: db, Impact: impact}
				p.own = ownFactsOf(r.model, p)
				return impactSize(p)
			}

			assert.Equal(t, tc.start, size())
			assert.Equal(t, 1, size(service))
			assert.Equal(t, 2, size(service, api))
		})
	}
}

// A cause that only says the root was created is no news for an incident
// that told the root; one that blames a later release of it is.
func TestTheRootsCreationIsNoNews(t *testing.T) {
	db := inventory.CoreID(kube.KindDeployment, "shop", "db")
	r := newRig(t, Config{})
	r.relate(inventory.CoreID(kube.KindPod, "shop", "db-1"),
		inventory.OwnedBy, db)
	created := inventory.Change{Entity: db, At: at(0), Revision: "1",
		Created: true}
	_, err := r.model.Apply(inventory.Observation{Kind: inventory.Changed,
		Entity: db, At: at(0), Change: created})
	require.NoError(t, err)
	told := func(change *inventory.Change) string {
		p := incidentOf(db, nil)
		if change != nil {
			p.Cause = &rootcause.CauseRecord{Rule: "self", Root: db,
				Change: change}
		}
		p.own = ownFactsOf(r.model, p)
		return fingerprint(p)
	}

	assert.Equal(t, told(nil), told(&created))
	assert.NotEqual(t, told(nil), told(&inventory.Change{Entity: db,
		At: at(1), Revision: "2"}))
}

// A clear cause is not replaced by a weaker one that only adds that the
// root was created; a weaker one that names a later change replaces it.
func TestTheRootsCreationDoesNotReplaceAClearerCause(t *testing.T) {
	report := inventory.CoreID(kube.KindCronJob, "shop", "report")
	p := &Incident{Root: report, own: ownFacts{born: at(0)},
		Cause: &rootcause.CauseRecord{Rule: "log-names-own-setup",
			Root: report, Score: 0.69}}
	weaker := func(change inventory.Change) *rootcause.CauseRecord {
		return &rootcause.CauseRecord{Rule: "self", Root: report,
			Score: 0.6, Change: &change}
	}

	assert.True(t, p.stepsDown(weaker(inventory.Change{Entity: report,
		At: at(0), Created: true})))
	assert.False(t, p.stepsDown(weaker(inventory.Change{Entity: report,
		At: at(time.Minute)})))
}
