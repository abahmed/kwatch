package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

// restartWithClocks saves state as the previous run's clocks, then
// starts a new run on the same store at restartBase.
func restartWithClocks(t *testing.T, state clockState) *harness {
	t.Helper()
	store := NewIncidentStore(openTempStore(t))
	require.NoError(t, store.(clockStore).SaveClocks(state))
	h := newHarnessWith(t, restartBase, func(d *Dependencies) {
		d.Store = store
	})
	h.engine.started = restartBase
	require.NoError(t, h.engine.restore())
	return h
}

// savedClocks are clocks saved before restartBase by gap: one waited
// out state of the service-b deployment, from a run that began an hour
// before.
func savedClocks(gap time.Duration) clockState {
	return clockState{V: clockVersion, SavedAt: restartBase.Add(-gap),
		Started: restartBase.Add(-time.Hour),
		Onsets: []detection.OnsetClock{{Entity: restartDeploy,
			Key: "sustained/no-ready-backends",
			At:  restartBase.Add(-3 * time.Minute)}},
		Entities: []inventory.EntityClock{{Entity: restartDeploy,
			FirstSeen: restartBase.Add(-time.Hour)}}}
}

// After a short downtime the clocks come back: the detector's wait and
// the floor of the earlier run.
func TestRestartRestoresDetectionClocks(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	assert.True(t, h.engine.deps.Detectors.Watching(restartDeploy))
	assert.Equal(t, restartBase.Add(-time.Hour), h.engine.started)
	assert.True(t, h.engine.storage.clocksRestored)
}

// After a downtime longer than maxClockGap, or with clocks of another
// version, every clock starts again: a state may have ended and come
// back while nobody watched.
func TestRestartIgnoresStaleDetectionClocks(t *testing.T) {
	for name, state := range map[string]clockState{
		"long downtime":   savedClocks(maxClockGap + time.Minute),
		"from the future": savedClocks(-time.Minute),
		"other version": func() clockState {
			s := savedClocks(time.Minute)
			s.V = clockVersion + 1
			return s
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			h := restartWithClocks(t, state)
			assert.False(t, h.engine.deps.Detectors.Watching(restartDeploy))
			assert.Equal(t, restartBase, h.engine.started)
		})
	}
}

// A run that restored clocks saves none before the sources synced, so
// a second restart in between still finds the earlier ones; once
// synced, it saves once per interval and on the final save.
func TestClocksSavedOncePerIntervalAfterSync(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	assert.Nil(t, h.engine.clocksDue(restartBase, true), "not synced")
	h.engine.storage.reconciled = true
	first := h.engine.clocksDue(restartBase, false)
	require.NotNil(t, first)
	assert.Equal(t, restartBase.Add(-time.Hour), first.Started)
	assert.Nil(t, h.engine.clocksDue(restartBase.Add(time.Minute), false))
	assert.NotNil(t, h.engine.clocksDue(restartBase.Add(time.Minute), true))
}

// A state file without clocks, as an older version writes, restores
// none, and a saved value with fields this version does not know still
// loads.
func TestClocksMissingOrWithUnknownFields(t *testing.T) {
	s := openTempStore(t)
	store := NewIncidentStore(s)
	_, found, err := store.(clockStore).LoadClocks()
	require.NoError(t, err)
	assert.False(t, found)

	newer := map[string]any{"V": clockVersion,
		"SavedAt": restartBase, "Later": []string{"x"}}
	require.NoError(t, storage.StateValues[map[string]any](s).Put(
		clocksKey, newer))
	got, found, err := store.(clockStore).LoadClocks()
	require.NoError(t, err)
	require.True(t, found)
	assert.True(t, got.SavedAt.Equal(restartBase))
}

// A wait counted from an attribute's Since has no onset: a claim
// Pending since it was created changed nothing since. Its entity is
// saved while its recheck is pending, so the wait survives a restart.
func TestClocksKeepAnEntityStillWaiting(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	claim := inventory.CoreID("persistentvolumeclaim", "data", "db")
	obs := observed(claim, map[string]inventory.Value{
		"phase": inventory.Text("Pending")})
	obs.At = restartBase.Add(-30 * time.Minute)
	_, err := h.engine.deps.Model.Apply(obs)
	require.NoError(t, err)
	waiting := h.engine.storage.newRechecks()

	saved := func() bool {
		for _, c := range h.engine.exportClocks(restartBase).Entities {
			if c.Entity == claim {
				return true
			}
		}
		return false
	}
	assert.False(t, saved(), "nothing changed, nothing waits")
	waiting.schedule(claim, restartBase.Add(time.Minute))
	assert.True(t, saved(), "its wait is counting down")
}

// The versions of a failing pod's workload are saved with the clocks:
// their first sighting tells a version older than a release from the
// newest, which decides whether the release is blamed.
func TestClocksKeepTheVersionsOfAFailingWorkload(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	sts := inventory.CoreID(kube.KindStatefulSet, "data", "queue")
	old := inventory.CoreID(kube.KindControllerRevision, "data", "queue-1")
	pod := inventory.CoreID(kube.KindPod, "data", "queue-0")
	app := inventory.CoreID(kube.KindContainer, "data", "queue-0/app")
	for _, obs := range []inventory.Observation{
		observed(sts, nil), observed(old, nil), observed(pod, nil),
		observed(app, nil), related(old, inventory.OwnedBy, sts),
		related(pod, inventory.OwnedBy, sts),
		related(app, inventory.PartOf, pod),
	} {
		obs.At = restartBase.Add(-time.Hour)
		_, err := h.engine.deps.Model.Apply(obs)
		require.NoError(t, err)
	}
	saved := func() bool {
		for _, c := range h.engine.exportClocks(restartBase).Entities {
			if c.Entity == old {
				return true
			}
		}
		return false
	}
	assert.False(t, saved(), "nothing fails")
	h.engine.findings[app] = []detection.Finding{{Entity: app,
		Reason: "CrashLoopBackOff"}}
	assert.True(t, saved(), "a pod of the workload fails")
}

// The EndpointSlices of a failing Service are saved with the clocks:
// their ready count says since when it is empty, and without its clock
// the restart's list would date that at the restart, after the failures
// it came before.
func TestClocksKeepWhatBacksAFailingService(t *testing.T) {
	h := restartWithClocks(t, savedClocks(time.Minute))
	svc := inventory.CoreID(kube.KindService, "shop", "db")
	slice := inventory.CoreID(kube.KindEndpointSlice, "shop", "db-1")
	for _, obs := range []inventory.Observation{
		observed(svc, nil),
		observed(slice, map[string]inventory.Value{
			kube.AttrEndpointsReady: inventory.Number(0)}),
		related(slice, inventory.Backs, svc),
	} {
		obs.At = restartBase.Add(-time.Hour)
		_, err := h.engine.deps.Model.Apply(obs)
		require.NoError(t, err)
	}
	saved := func() bool {
		for _, c := range h.engine.exportClocks(restartBase).Entities {
			if c.Entity == slice {
				return true
			}
		}
		return false
	}
	assert.False(t, saved(), "nothing fails")
	h.engine.findings[svc] = []detection.Finding{{Entity: svc,
		Reason: "ServiceNoEndpoints"}}
	assert.True(t, saved(), "the Service it backs fails")
}
