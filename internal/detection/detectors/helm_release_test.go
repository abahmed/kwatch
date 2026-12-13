package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// helmModel builds release "service-b" in "shop" at revision 12 with
// status, which it got age ago, and a Deployment the release deploys.
func helmModel(
	status string, age time.Duration,
) (*inventory.Model, inventory.EntityID) {
	m := newTestModel()
	release := kube.HelmReleaseID("shop", "service-b")
	put(m, release, t0, map[string]inventory.Value{
		kube.AttrHelmStatus:       inventory.Text(status),
		kube.AttrHelmRevision:     inventory.Number(12),
		kube.AttrHelmStatusSince:  inventory.Time(t0.Add(-age)),
		kube.AttrHelmGoodRevision: inventory.Number(11),
	})
	put(m, newID(kube.KindDeployment, "shop", "service-b-api"), t0,
		map[string]inventory.Value{
			kube.AttrRelease: inventory.Text("service-b"),
		})
	put(m, newID(kube.KindDeployment, "shop", "other"), t0,
		map[string]inventory.Value{
			kube.AttrRelease: inventory.Text("service-b-old"),
		})
	return m, release
}

func detectHelm(m *inventory.Model, id inventory.EntityID,
) []detection.Finding {
	return NewHelmRelease(0).Detect(testDetectorContext(m, t0),
		entityOf(m, id))
}

func TestHelmReleaseFailedRaises(t *testing.T) {
	m, id := helmModel("failed", 20*time.Minute)
	got := detectHelm(m, id)
	require.Len(t, got, 1)
	f := got[0]
	assert.Equal(t, "HelmReleaseFailed", f.Reason)
	assert.Equal(t, detection.Warning, f.Severity)
	assert.True(t, t0.Add(-20*time.Minute).Equal(f.Since))
	assert.Equal(t, "Helm release has failed to upgrade or roll back "+
		"at revision 12", f.Summary)
	assert.Contains(t, f.Evidence, detection.Evidence{
		Label: detection.EvidenceHelmGoodRevision, Value: "11"})
	assert.Contains(t, f.Evidence, detection.Evidence{
		Label: detection.EvidenceHelmWorkload,
		Value: "deployment/service-b-api"})
	assert.NotContains(t, f.Evidence, detection.Evidence{
		Label: detection.EvidenceHelmWorkload, Value: "deployment/other"})
}

func TestHelmReleaseStuckAfterHold(t *testing.T) {
	m, id := helmModel("pending-upgrade", 25*time.Minute)
	got := detectHelm(m, id)
	require.Len(t, got, 1)
	assert.Equal(t, "HelmReleaseStuck", got[0].Reason)
	assert.Contains(t, got[0].Summary,
		"stuck in pending-upgrade at revision 12 since")
}

// A release stuck since an earlier day says that day, and its year
// when it is not this one, not only a time of day.
func TestHelmReleaseStuckSinceSaysItsDate(t *testing.T) {
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for since, want := range map[time.Time]string{
		time.Date(2026, 12, 13, 8, 5, 0, 0, time.UTC): "08:05 UTC",
		time.Date(2026, 11, 2, 8, 5, 0, 0, time.UTC):  "Nov 2 08:05 UTC",
		time.Date(2025, 7, 2, 14, 42, 0, 0, time.UTC): "Jul 2, 2025 " +
			"14:42 UTC",
	} {
		assert.Equal(t, want, clockSince(since, now))
	}
	m, id := helmModel("uninstalling", 400*24*time.Hour)
	got := detectHelm(m, id)
	require.Len(t, got, 1)
	assert.Contains(t, got[0].Summary, "since "+
		t0.Add(-400*24*time.Hour).UTC().Format("Jan 2, 2006"))
}

func TestHelmReleaseQuietCases(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		age    time.Duration
	}{
		{"deployed", "deployed", time.Hour},
		{"superseded", "superseded", time.Hour},
		{"uninstalled", "uninstalled", time.Hour},
		{"pending shorter than the hold", "pending-install",
			DefaultHelmPendingHold - time.Minute},
		{"uninstalling shorter than the hold", "uninstalling",
			time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, id := helmModel(tc.status, tc.age)
			assert.Empty(t, detectHelm(m, id))
		})
	}
}

func TestHelmReleaseUnsyncedSaysNothing(t *testing.T) {
	m, id := helmModel("failed", time.Hour)
	r := detection.NewRegistry(func(k inventory.Kind) bool {
		return k != kube.KindHelmRelease
	}, NewHelmRelease(0))
	assert.Empty(t, r.Evaluate(m, t0, id).Findings)
}

func TestHelmReleaseFirstRevisionIsInstall(t *testing.T) {
	assert.Equal(t, "install", helmAction(1))
}

// A release evaluated while its watch is still listing says nothing
// yet, and notes the wait: the engine evaluates it again once the
// release kind is synced, instead of at the next informer resync.
func TestHelmReleaseWaitsForItsWatchToSync(t *testing.T) {
	m, id := helmModel("uninstalling", 30*24*time.Hour)
	synced := false
	r := detection.NewRegistry(func(kind inventory.Kind) bool {
		return kind != kube.KindHelmRelease || synced
	}, NewHelmRelease(0))

	ev := r.Evaluate(m, t0, id)
	assert.Empty(t, ev.Findings)
	assert.Contains(t, ev.Unsynced, kube.KindHelmRelease)

	synced = true
	ev = r.Evaluate(m, t0, id)
	require.Len(t, ev.Findings, 1)
	assert.Equal(t, "HelmReleaseStuck", ev.Findings[0].Reason)
}
