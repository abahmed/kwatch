package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// cascade is a database whose crash takes a caller down: db fails by
// itself, and the failure of api's pod is blamed on db.
type cascade struct {
	db, api, apiPod inventory.EntityID
	dbDown, apiDown detection.Finding
}

func newCascade() cascade {
	c := cascade{
		db:     entity(kube.KindDeployment, "db"),
		api:    entity(kube.KindDeployment, "api"),
		apiPod: entity(kube.KindPod, "api-1"),
	}
	c.dbDown = sig(c.db, reasons.DeploymentUnavailable, detection.Warning)
	c.apiDown = sig(c.apiPod, reasons.CrashLoopBackOff, detection.Warning)
	return c
}

// model puts the cascade's objects into r's model.
func (c cascade) model(r *rig) {
	r.observe(c.db)
	r.observe(c.api)
	r.observe(c.apiPod)
	r.relate(c.apiPod, inventory.OwnedBy, c.api)
}

// savedCascade announces the cascade as one incident rooted at db and
// returns its records.
func savedCascade(t *testing.T, c cascade) []Record {
	t.Helper()
	old := newRig(t, Config{})
	c.model(old)
	old.cause(c.apiPod, c.db, "db is down")
	old.raise(at(0), c.dbDown, c.apiDown)
	require.Len(t, tickEvery(old, 0, 5*time.Minute), 1)
	require.Equal(t, c.db, old.only().Root)
	return old.m.Export()
}

// restoredCascade is a new run restored from records, whose rebuilt
// model no longer ties api's failure to db.
func restoredCascade(t *testing.T, c cascade, records []Record) *rig {
	t.Helper()
	r := newRig(t, Config{})
	c.model(r)
	r.m.Restore(records, at(20*time.Minute))
	r.raise(at(6*time.Minute), c.dbDown, c.apiDown)
	return r
}

// After a restart, the failure of an object a restored incident was
// saved with goes back to that incident, although the rebuilt model no
// longer shows why: no incident of its own is opened, and it stays
// there after the restore grace while nothing new is known.
func TestRestoredIncidentTakesBackItsSavedFailures(t *testing.T) {
	c := newCascade()
	records := savedCascade(t, c)
	r := restoredCascade(t, c, records)

	assert.NotContains(t, r.m.byRoot, c.api.String(),
		"api's failure opened an incident of its own")
	p := r.of(c.db)
	assert.Equal(t, records[0].ID, p.ID)
	assert.Contains(t, p.Members, c.apiDown.Key())

	var got []Decision
	for now := 6 * time.Minute; now <= 40*time.Minute; now += time.Minute {
		got = append(got, r.tick(at(now))...)
		r.raise(at(now), c.apiDown)
	}
	for _, d := range got {
		assert.NotEqual(t, Announce, d.Action, "announced %s",
			d.Incident.Root)
	}
	assert.Contains(t, r.of(c.db).Members, c.apiDown.Key())
}

// A failure of a saved workload that joined the restored incident on
// evidence stays there when the rebuilt model loses that evidence: the
// root's own failure is only a symptom, so nothing else keeps it.
func TestRestoredIncidentKeepsAFailureWhoseEvidenceLapsed(t *testing.T) {
	c := newCascade()
	c.dbDown.Symptom = true
	records := savedCascade(t, c)
	r := restoredCascade(t, c, records)
	pod := entity(kube.KindPod, "api-2")
	r.observe(pod)
	r.relate(pod, inventory.OwnedBy, c.api)
	down := sig(pod, reasons.CrashLoopBackOff, detection.Warning)
	r.cause(pod, c.db, "db is down")
	r.raise(at(7*time.Minute), down)
	require.Contains(t, r.of(c.db).Members, down.Key())

	delete(r.rule.causes, pod)
	r.raise(at(30*time.Minute), down)
	assert.Contains(t, r.of(c.db).Members, down.Key())
	assert.NotContains(t, r.m.byRoot, c.api.String())
}

// New evidence after the restart still moves a saved failure: a cause
// found elsewhere takes it there.
func TestRestoredIncidentGivesUpAFailureNewEvidenceMoves(t *testing.T) {
	c := newCascade()
	records := savedCascade(t, c)
	r := newRig(t, Config{})
	c.model(r)
	cache := entity(kube.KindDeployment, "cache")
	r.observe(cache)
	r.cause(c.apiPod, cache, "cache is down")
	r.m.Restore(records, at(20*time.Minute))
	r.raise(at(6*time.Minute), c.dbDown, c.apiDown)

	assert.NotContains(t, r.of(c.db).Members, c.apiDown.Key())
	assert.Contains(t, r.of(cache).Members, c.apiDown.Key())
}

// A configuration risk is never put back into a restored incident by
// its object, whatever the incident was saved with.
func TestRestoredIncidentDoesNotTakeBackRisks(t *testing.T) {
	c := newCascade()
	records := savedCascade(t, c)
	r := newRig(t, Config{})
	c.model(r)
	r.m.Restore(records, at(20*time.Minute))
	risk := sig(c.apiPod, "Risk.NoMemoryLimit", detection.Info)
	risk.Advisory = true
	r.raise(at(6*time.Minute), c.dbDown, risk)
	assert.NotContains(t, r.of(c.db).Members, risk.Key())
}

// A record saved before the restored incident kept its members has
// nothing to take back: its failures are placed as before.
func TestRestoredIncidentWithoutSavedMembersPlacesAsBefore(t *testing.T) {
	c := newCascade()
	records := savedCascade(t, c)
	for i := range records {
		records[i].Members, records[i].MemberKeys = nil, nil
		records[i].Reasons = nil
	}
	r := restoredCascade(t, c, records)
	assert.NotContains(t, r.of(c.db).Members, c.apiDown.Key())
	assert.Contains(t, r.m.byRoot, c.api.String())
}
