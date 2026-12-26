package app

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/license/licensetest"
	"github.com/abahmed/kwatch/internal/metrics"
)

const testLID = "lic_testlicense1234"

// testClock is a clock the test moves.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// licenseWorld is a fake license server with the keys it signs under.
type licenseWorld struct {
	t     *testing.T
	clock *testClock
	pub   ed25519.PublicKey
	priv  ed25519.PrivateKey
	srv   *httptest.Server

	mu       sync.Mutex
	calls    map[string]int
	instance string
	ttl      time.Duration
	reject   string // error code to answer with, status 403
	// plainRefusal leaves the signature out of a refusal.
	plainRefusal bool
}

func newLicenseWorld(t *testing.T) *licenseWorld {
	t.Helper()
	seed := sha256.Sum256([]byte("kwatch-app-license-test"))
	priv := ed25519.NewKeyFromSeed(seed[:])
	w := &licenseWorld{
		t: t, clock: &testClock{t: time.Now().Truncate(time.Second)},
		pub: priv.Public().(ed25519.PublicKey), priv: priv,
		calls: map[string]int{}, ttl: 3 * 24 * time.Hour,
	}
	w.srv = httptest.NewServer(http.HandlerFunc(w.serve))
	t.Cleanup(w.srv.Close)
	return w
}

func (w *licenseWorld) verifier() *license.Verifier {
	return license.NewVerifier(map[string]ed25519.PublicKey{"v1": w.pub})
}

func (w *licenseWorld) key(plan string, expiresIn time.Duration) string {
	now := w.clock.Now()
	return licensetest.SignKey(license.Key{
		V: 1, KID: "v1", LID: testLID, Acc: "acct", Plan: plan,
		Iat: now.Unix(), Exp: now.Add(expiresIn).Unix(), Max: 5,
	}, w.priv)
}

func (w *licenseWorld) count(path string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls[path]
}

func (w *licenseWorld) total() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, c := range w.calls {
		n += c
	}
	return n
}

func (w *licenseWorld) serve(rw http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls[r.URL.Path]++
	now := w.clock.Now()
	reply := func(status int, body map[string]any) {
		body["srv_time"] = now.Unix()
		rw.WriteHeader(status)
		_ = json.NewEncoder(rw).Encode(body)
	}
	var req map[string]any
	_ = json.Unmarshal(raw, &req)
	str := func(k string) string { s, _ := req[k].(string); return s }
	if w.reject != "" {
		body := map[string]any{"error": w.reject}
		if !w.plainRefusal {
			body["verdict"] = w.refusal(str, now)
		}
		reply(http.StatusForbidden, body)
		return
	}
	if r.URL.Path == "/license/check" {
		reply(http.StatusOK, map[string]any{"ok": true})
		return
	}
	if p := r.URL.Path; p == "/license/activate" || p == "/license/move" {
		w.instance = str("instance_pub")
	}
	if r.URL.Path == "/license/deactivate" {
		reply(http.StatusOK, map[string]any{"ok": true})
		return
	}
	lease := licensetest.SignLease(license.Lease{
		KID: "v1", LID: testLID, ClusterUUID: str("cluster_uuid"),
		ClusterProof: str("cluster_proof"), InstancePub: w.instance,
		Plan: license.PlanPro, LicExp: now.Add(300 * 24 * time.Hour).Unix(),
		Iat: now.Unix(), Nbf: now.Add(-time.Hour).Unix(),
		Exp: now.Add(w.ttl).Unix(), SrvTime: now.Unix(),
	}, w.priv)
	reply(http.StatusOK, map[string]any{"lease": lease})
}

// refusal signs w.reject for the request whose fields str reads.
func (w *licenseWorld) refusal(
	str func(string) string, now time.Time,
) string {
	cluster := str("cluster_uuid")
	if cluster == "" {
		cluster = str("cluster") // the name /license/check uses
	}
	return licensetest.SignRefusal(license.Refusal{
		KID: "v1", LID: testLID, ClusterUUID: cluster,
		Nonce: str("nonce"), Verdict: license.Verdict(w.reject),
		Iat: now.Unix(), SrvTime: now.Unix(),
	}, w.priv)
}

// licensedDeps is a leader-session fixture whose license points at w.
func licensedDeps(
	t *testing.T, w *licenseWorld, key string,
) *serverDeps {
	t.Helper()
	deps := activeDeps(t)
	useLease(t, deps)
	useWorldClients(deps, w)
	_, err := deps.clients.Kubernetes.CoreV1().Namespaces().Create(
		context.Background(), &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Name: "kube-system", UID: types.UID("uid-kube-system"),
		}}, metav1.CreateOptions{})
	require.NoError(t, err)
	ns := kubeclient.GetNamespace()
	_, err = deps.clients.Kubernetes.CoreV1().Secrets(ns).Create(
		context.Background(), emptyInstanceSecret(ns), metav1.CreateOptions{})
	require.NoError(t, err)
	deps.license = &licenseSetup{
		key: key, endpoint: w.srv.URL, verifier: w.verifier(),
		now: w.clock.Now, tick: 10 * time.Millisecond,
		settle: 30 * time.Millisecond, initialSync: 5 * time.Second,
	}
	return deps
}

// emptyInstanceSecret is the Secret the manifests ship: Opaque, no data.
func emptyInstanceSecret(namespace string) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: licenseInstanceSecret, Namespace: namespace,
	}, Type: corev1.SecretTypeOpaque}
}

func instanceSecret(
	t *testing.T, deps *serverDeps,
) (*corev1.Secret, bool) {
	t.Helper()
	list, err := deps.clients.Kubernetes.CoreV1().Secrets("").
		List(context.Background(), metav1.ListOptions{})
	require.NoError(t, err)
	for i := range list.Items {
		if list.Items[i].Name == licenseInstanceSecret {
			return &list.Items[i], true
		}
	}
	require.Empty(t, list.Items, "no other Secret may be created")
	return nil, false
}

// runSession runs a leader session and returns its result channel and a
// stop function.
func runSession(
	t *testing.T, deps *serverDeps,
) (<-chan error, context.CancelFunc) {
	t.Helper()
	deps.readiness.begin(1, false)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() { done <- runActiveComponents(ctx, deps) }()
	return done, cancel
}

func awaitSession(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("leader session did not end")
		return nil
	}
}

func scrapeMetrics(t *testing.T) string {
	t.Helper()
	rr := httptest.NewRecorder()
	metrics.DefaultRegistry().Handler().ServeHTTP(
		rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rr.Body.String()
}

// activated runs a first session so a lease is cached, then returns deps
// ready for the next one.
func activated(t *testing.T, w *licenseWorld, key string) *serverDeps {
	t.Helper()
	deps := licensedDeps(t, w, key)
	done, stop := runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)
	stop()
	require.NoError(t, awaitSession(t, done))
	return deps
}

func TestLicenseGraceDoesNotRestartTheSession(t *testing.T) {
	w := newLicenseWorld(t)
	w.ttl = time.Hour
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	done, stop := runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)

	w.clock.Advance(2 * time.Hour) // past the lease, inside the grace
	require.Eventually(t, func() bool {
		return metrics.DefaultRegistry().LicenseStateIndex.Load() == 4
	}, 5*time.Second, 5*time.Millisecond, "state never became grace")
	time.Sleep(300 * time.Millisecond) // many settle times
	require.False(t, deps.licenseRestart.Load(),
		"active to grace keeps watching and must not restart")
	require.Contains(t, scrapeMetrics(t),
		`kwatch_license_state{state="grace"} 1`)

	stop()
	require.NoError(t, awaitSession(t, done))
}

func TestLicenseExpiryRestartsTheSessionOnce(t *testing.T) {
	w := newLicenseWorld(t)
	deps := activated(t, w, w.key(license.PlanPro, 300*24*time.Hour))
	done, _ := runSession(t, deps)
	require.Eventually(t, deps.healthServer.Ready, 15*time.Second,
		5*time.Millisecond)

	w.clock.Advance(15 * 24 * time.Hour) // past the lease and its grace

	require.ErrorIs(t, awaitSession(t, done), errLicenseChanged)
	require.True(t, deps.licenseRestart.Load())
	require.Contains(t, scrapeMetrics(t),
		`kwatch_license_state{state="expired"} 1`)
	// The channel results exactly once: nothing more arrives.
	select {
	case err := <-done:
		t.Fatalf("second session result: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestLicenseRestartRequestIsIdempotent(t *testing.T) {
	l := &licenseSession{
		deps: &serverDeps{}, restart: make(chan struct{}),
	}
	st := license.Status{State: license.StateExpired}
	l.requestRestart(st)
	l.requestRestart(st)
	l.requestRestart(st)
	select {
	case <-l.restarted():
	default:
		t.Fatal("restart was not requested")
	}
	require.True(t, l.deps.licenseRestart.Load())
}
