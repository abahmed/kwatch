package app

import (
	"context"
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/storage"
)

func licenseReason(deps *serverDeps) string {
	return deps.healthServer.ComponentStatuses()[licenseComponent].Reason
}

// awaitIdle waits until the session said why it does not watch, and
// checks that no component of the monitoring was started.
func awaitIdle(t *testing.T, deps *serverDeps, reason string) {
	t.Helper()
	require.Eventually(t, func() bool {
		return licenseReason(deps) == reason && deps.sessionLive.Load()
	}, 15*time.Second, 5*time.Millisecond)
	time.Sleep(100 * time.Millisecond)
	require.False(t, deps.healthServer.Ready())
	statuses := deps.healthServer.ComponentStatuses()
	for _, name := range []string{"pipeline", "heartbeat", "alive",
		"upgrader", "rbac"} {
		require.NotContains(t, statuses, name)
	}
}

func instanceData(t *testing.T, deps *serverDeps) map[string][]byte {
	t.Helper()
	secret, err := deps.clients.Kubernetes.CoreV1().
		Secrets(kubeclient.GetNamespace()).Get(context.Background(),
		licenseInstanceSecret, metav1.GetOptions{})
	require.NoError(t, err)
	return secret.Data
}

func TestLicenseWithoutAKeyWatchesNothing(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, "")
	done, stop := runSession(t, deps)

	awaitIdle(t, deps, "license_no_key")
	stop()
	require.NoError(t, awaitSession(t, done))
	require.Zero(t, w.total(), "no key, no call")
	require.Empty(t, instanceData(t, deps))
	require.False(t, deps.licenseRestart.Load())
}

func TestLicenseValidKeyWatchesFromTheFirstSession(t *testing.T) {
	w := newLicenseWorld(t)
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	require.False(t, deps.licenseRestart.Load())
	require.Equal(t, 1, w.count("/license/activate"))
	require.Len(t, instanceData(t, deps)[licenseInstanceKeyField],
		ed25519.SeedSize)
	require.Contains(t, scrapeMetrics(t),
		`kwatch_license_state{state="active"} 1`)

	done, stop := runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)
	stop()
	require.NoError(t, awaitSession(t, done))
	require.Equal(t, 1, w.count("/license/activate"),
		"the cached lease is reused")
	require.Zero(t, w.count("/license/renew"))
}

// A server that is down stops nothing: the cached lease carries the
// cluster.
func TestLicenseServerDownKeepsARegisteredClusterWatched(t *testing.T) {
	w := newLicenseWorld(t)
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	w.srv.Close()
	w.clock.Advance(2 * 24 * time.Hour)
	done, stop := runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)
	stop()
	require.NoError(t, awaitSession(t, done))
}

func (w *licenseWorld) refuse(verdict string) {
	w.mu.Lock()
	w.reject = verdict
	w.mu.Unlock()
}

func TestLicenseRefusedAtTheFirstStartWaitsForARegistration(t *testing.T) {
	w := newLicenseWorld(t)
	w.refuse("revoked")
	deps := licensedDeps(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	done, stop := runSession(t, deps)

	awaitIdle(t, deps, "license_refused")
	stop()
	require.NoError(t, awaitSession(t, done))

	w.refuse("") // registered again: the next session watches
	done, stop = runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)
	stop()
	require.NoError(t, awaitSession(t, done))
}

// A refusal while kwatch watches ends the session only after its notice,
// and a restart in between does not move the deadline.
func TestLicenseRefusalStopsAfterItsNotice(t *testing.T) {
	w := newLicenseWorld(t)
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	w.refuse("released")
	w.clock.Advance(25 * time.Hour) // a renewal is due
	done, stop := runSession(t, deps)
	require.Eventually(t, func() bool {
		return licenseReason(deps) == "license_ending" &&
			deps.healthServer.Ready()
	}, 15*time.Second, 5*time.Millisecond)
	require.NotEmpty(t, instanceData(t, deps)[licenseRefusalField])
	stop()
	require.NoError(t, awaitSession(t, done))

	w.clock.Advance(6 * 24 * time.Hour)
	done, _ = runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)
	w.clock.Advance(24*time.Hour + time.Second)
	require.ErrorIs(t, awaitSession(t, done), errLicenseChanged)
	require.True(t, deps.licenseRestart.Load())
}

func TestLicenseUntrustedKeyIsInvalidWithTheDefaultVerifier(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	deps.license.verifier = nil // production trusts its own keys only
	done, stop := runSession(t, deps)

	awaitIdle(t, deps, "license_invalid")
	stop()
	require.NoError(t, awaitSession(t, done))
	require.Zero(t, w.total())
}

// brokenKube panics on every use.
type brokenKube struct{ kubernetes.Interface }

// A crash while licensing starts must not take the monitoring down.
func TestLicenseThatCrashesAtTheStartKeepsWatching(t *testing.T) {
	l := &licenseSession{deps: &serverDeps{}, now: time.Now,
		disk:    diskState{store: openTestStore(t)},
		tracker: &renewTracker{now: time.Now}}
	l.deps.clients.Kubernetes = brokenKube{}

	st := l.startManager(
		context.Background(), &licenseSetup{key: "KW1-x"})

	require.True(t, st.State.Watching())
	require.True(t, l.broken)
}

// The refusal survives a lost data volume through the Secret, and a
// cleared one does not come back from it.
func TestLicenseRefusalSurvivesALostVolume(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, "")
	open := func(s *storage.Store) *mirroredLeaseStore {
		return newMirroredLeaseStore(diskState{store: s},
			deps.clients.Kubernetes, w.verifier())
	}
	rec := license.RefusalRecord{Verdict: license.VerdictRevoked,
		LID: testLID, Key: "k", Cluster: "c", Since: stateNow,
		Until: stateNow.Add(license.RefusalNotice)}
	first := open(openTestStore(t))
	require.NoError(t, first.SaveRefusal(rec))

	got, err := open(openTestStore(t)).LoadRefusal()
	require.NoError(t, err)
	require.Equal(t, rec, got)

	require.NoError(t, first.SaveRefusal(license.RefusalRecord{}))
	got, err = first.LoadRefusal()
	require.NoError(t, err)
	require.Zero(t, got)
}
