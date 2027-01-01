package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// app's pod fails because db, a Deployment whose pod crash-loops, is
// down: one incident rooted at db, blaming db, is announced. db recovers
// at 5m and app keeps failing with no cause. Its failure leaves for an
// incident of its own whether or not kwatch restarted at 3m, while db
// still failed: a restored incident keeps a failure only while its root
// still fails, also when the root had no finding of its own.
func TestRestoredIncidentLetsGoOnceItsRootRecovered(t *testing.T) {
	for _, own := range []bool{false, true} {
		for _, restart := range []bool{false, true} {
			root, cause := rejoinAfterRootRecovered(t, own, restart)
			assert.Equal(t, "app", root,
				"own finding %v, restart %v", own, restart)
			assert.False(t, cause, "own finding %v, restart %v: db "+
				"recovered at 5m", own, restart)
		}
	}
}

// A root that never failed by itself, such as a Secret the pods of app
// cannot read, shows no recovery: after a restart it keeps app's failure
// past the restore grace although the rebuilt model no longer ties the
// failure to it.
func TestRestoredIncidentKeepsAFailureOfARootThatNeverFailed(t *testing.T) {
	secret := entity(kube.KindSecret, "creds")
	old := newRig(t, Config{})
	_, _, appPod := dbAndApp(old)
	old.observe(secret)
	old.cause(appPod, secret, "creds lacks a key")
	down := crashSig(appPod)
	old.raise(at(0), down)
	tickEvery(old, 0, 5*time.Minute)
	require.Equal(t, secret, old.only().Root)

	r := newRig(t, Config{})
	dbAndApp(r)
	r.observe(secret)
	r.m.Restore(old.m.Export(), at(20*time.Minute))
	for d := 6 * time.Minute; d <= 40*time.Minute; d += time.Minute {
		r.raise(at(d), down)
		r.tick(at(d))
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	assert.Equal(t, secret, r.m.incidents[r.m.byMember[down.Key()]].Root)
}

// rejoinAfterRootRecovered plays the story and returns the root of the
// incident that holds app's failure at 60m and whether it states a
// cause. own gives db a failure of its own; restart restores at 3m.
func rejoinAfterRootRecovered(
	t *testing.T, own, restart bool,
) (string, bool) {
	r := newRig(t, Config{})
	db, dbPod, appPod := dbAndApp(r)
	dbCrash, appDown := crashSig(dbPod), notReadySig(appPod)
	dbOwn := sig(db, "ReplicasUnavailable", detection.Warning)
	failing := []detection.Finding{dbCrash}
	if own {
		failing = append(failing, dbOwn)
	}
	r.raise(at(0), failing...)
	r.cause(appPod, db, "db is down")
	r.raise(at(10*time.Second), appDown)
	for d := 15 * time.Second; d < 3*time.Minute; d += 15 * time.Second {
		r.tick(at(d))
	}
	if restart {
		nr := newRig(t, Config{})
		dbAndApp(nr)
		nr.cause(appPod, db, "db is down")
		nr.m.Restore(r.m.Export(), at(13*time.Minute))
		nr.raise(at(3*time.Minute), append(failing, appDown)...)
		r = nr
	}
	for d := 3 * time.Minute; d < 5*time.Minute; d += 15 * time.Second {
		r.tick(at(d))
	}
	delete(r.rule.causes, appPod)
	r.clear(at(5*time.Minute), failing...)
	again := appDown
	again.Summary = "still not ready"
	r.raise(at(5*time.Minute), again)
	for d := 5 * time.Minute; d < 60*time.Minute; d += 15 * time.Second {
		if d == 30*time.Minute {
			r.raise(at(d), appDown)
		}
		r.tick(at(d))
	}
	r.m.mu.Lock()
	defer r.m.mu.Unlock()
	p := r.m.incidents[r.m.byMember[appDown.Key()]]
	return p.Root.Name, p.Cause != nil
}

// dbAndApp lists Deployments db and app, each with one pod not ready.
func dbAndApp(r *rig) (db, dbPod, appPod inventory.EntityID) {
	db, dbPod = entity(kube.KindDeployment, "db"),
		entity(kube.KindPod, "db-1")
	app, appPod := entity(kube.KindDeployment, "app"),
		entity(kube.KindPod, "app-1")
	for _, id := range []inventory.EntityID{db, app} {
		r.setAttrs(id, map[string]inventory.Value{
			kube.AttrReplicas:      inventory.Number(1),
			kube.AttrReadyReplicas: inventory.Number(0)})
	}
	for _, id := range []inventory.EntityID{dbPod, appPod} {
		r.setAttrs(id, map[string]inventory.Value{
			kube.AttrReady: inventory.Bool(false)})
	}
	r.relate(dbPod, inventory.OwnedBy, db)
	r.relate(appPod, inventory.OwnedBy, app)
	return db, dbPod, appPod
}
