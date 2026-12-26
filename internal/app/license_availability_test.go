package app

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/client-go/tools/leaderelection"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/license"
)

// standbyElection is an election another pod has already won.
type standbyElection struct {
	callbacks leaderelection.LeaderCallbacks
}

func (e standbyElection) Run(ctx context.Context) {
	e.callbacks.OnNewLeader("another-pod")
	<-ctx.Done()
	e.callbacks.OnStoppedLeading()
}

func winsElection(
	c leaderelection.LeaderElectionConfig,
) (electionRunner, error) {
	return &fakeElection{
		callbacks: c.Callbacks, lose: make(chan struct{}),
	}, nil
}

func losesElection(
	c leaderelection.LeaderElectionConfig,
) (electionRunner, error) {
	return standbyElection{callbacks: c.Callbacks}, nil
}

// silentServer points deps at a license server that takes every call and
// never answers it. The channel gets a value for each call.
func silentServer(t *testing.T, deps *serverDeps) <-chan struct{} {
	t.Helper()
	calls := make(chan struct{}, 16)
	srv := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			calls <- struct{}{}
			<-r.Context().Done()
		}))
	t.Cleanup(srv.Close)
	deps.license.endpoint = srv.URL
	return calls
}

// startPod runs the election of deps with its health server listening,
// and returns what a probe of a path gets.
func startPod(
	t *testing.T, deps *serverDeps, factory electionFactory,
) func(path string) (int, string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close())
	server := health.NewHealthServerWithClock(
		config.HealthCheck{Enabled: true, Port: port}, clock.RealClock{})
	require.NoError(t, server.Open())
	deps.healthServer = server
	deps.readiness = newReadinessCoordinator(server)
	ctx, cancel := context.WithCancel(context.Background())
	served, done := make(chan error, 1), make(chan error, 1)
	go func() { served <- server.Serve(ctx) }()
	go func() { done <- runLeaderElectionWithFactory(ctx, deps, factory) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, awaitSession(t, done))
		require.NoError(t, server.Stop(context.Background()))
		<-served
	})
	return func(path string) (int, string) {
		resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", port, path))
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		return resp.StatusCode, string(body)
	}
}

func awaitCall(t *testing.T, calls <-chan struct{}) {
	t.Helper()
	select {
	case <-calls:
	case <-time.After(15 * time.Second):
		t.Fatal("the license server was never asked")
	}
}

// A first start that cannot reach the license server is never available,
// not even while it still waits for the first answer, and stays alive.
func TestFirstStartWithoutAnAnswerIsNeverAvailable(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	deps.license.initialSync = time.Second
	silentServer(t, deps)

	probe := startPod(t, deps, winsElection)

	sawChecking := false
	require.Eventually(t, func() bool {
		code, body := probe("/availabilityz")
		require.Equal(t, http.StatusServiceUnavailable, code)
		sawChecking = sawChecking || body == checkingLine
		alive, _ := probe("/healthz")
		require.Equal(t, http.StatusOK, alive)
		return body == notReadyPrefix+
			"cannot reach api.kwatch.dev:443; retrying"
	}, 15*time.Second, 10*time.Millisecond)
	require.True(t, sawChecking, "it said why while it was asking")
}

func TestFirstStartIsAvailableOnceTheServerAnswered(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	probe := startPod(t, deps, winsElection)
	require.Eventually(t, func() bool {
		code, _ := probe("/availabilityz")
		if code == http.StatusOK {
			require.NotZero(t, w.count("/license/activate"))
		}
		return code == http.StatusOK
	}, 15*time.Second, 5*time.Millisecond)
}

// A restart or an upgrade with a stored lease is available while it still
// waits for a server that does not answer.
func TestStoredLeaseIsAvailableWhileTheServerIsDown(t *testing.T) {
	w := newLicenseWorld(t)
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	w.clock.Advance(2 * licenseDay) // the renewal is due at the start
	deps.license.initialSync = time.Minute
	calls := silentServer(t, deps)

	probe := startPod(t, deps, winsElection)

	awaitCall(t, calls)
	code, body := probe("/availabilityz")
	require.Equal(t, http.StatusOK, code, body)
}

func TestStandbyIsAvailableWithoutALicenseDecision(t *testing.T) {
	w := newLicenseWorld(t)
	deps := licensedDeps(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	silentServer(t, deps)

	probe := startPod(t, deps, losesElection)

	require.Eventually(t, func() bool {
		code, _ := probe("/availabilityz")
		return code == http.StatusOK
	}, 5*time.Second, 5*time.Millisecond)
	code, body := probe("/readyz")
	require.Equal(t, http.StatusServiceUnavailable, code)
	require.Equal(t, "not ready", body)
}
