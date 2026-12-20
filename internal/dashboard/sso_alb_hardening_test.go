package dashboard

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/clock"
)

// albSign signs head and claims as an ALB does: ES256 over the text
// with its base64 padding.
func albSign(
	key *ecdsa.PrivateKey, head, claims map[string]any,
) string {
	h, _ := json.Marshal(head)
	body, _ := json.Marshal(claims)
	enc := base64.URLEncoding
	input := enc.EncodeToString(h) + "." + enc.EncodeToString(body)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		panic(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + enc.EncodeToString(sig)
}

// moveClock is a clock a test moves.
type moveClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *moveClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *moveClock) add(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

// albKeys serves the PEM public key of every kid it knows, counting
// the fetches. A kid in hold is not answered until release is closed.
type albKeys struct {
	srv     *httptest.Server
	key     *ecdsa.PrivateKey
	hits    atomic.Int32
	arrived chan string
	release chan struct{}
	hold    map[string]bool
	// delay slows every answer; only, when set, is the one kid that has
	// a key (the others are not found).
	delay time.Duration
	only  string
}

func newALBKeys(t *testing.T) *albKeys {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	k := &albKeys{key: key, arrived: make(chan string, 64),
		release: make(chan struct{}), hold: map[string]bool{}}
	k.srv = httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			k.hits.Add(1)
			kid := strings.TrimPrefix(r.URL.Path, "/keys/")
			k.arrived <- kid
			if k.hold[kid] {
				<-k.release
			}
			time.Sleep(k.delay)
			if k.only != "" && kid != k.only {
				http.NotFound(w, r)
				return
			}
			_ = pem.Encode(w, &pem.Block{Type: "PUBLIC KEY", Bytes: der})
		}))
	t.Cleanup(func() {
		select {
		case <-k.release:
		default:
			close(k.release)
		}
		k.srv.Close()
	})
	return k
}

func (k *albKeys) verifier(t *testing.T) (*albVerifier, *moveClock) {
	t.Helper()
	clk := &moveClock{at: ssoNow}
	v, err := newALBVerifier(ProxyOptions{KeyURL: k.srv.URL + "/keys/{kid}",
		Signer: albSigner, Issuer: "https://idp.example.com",
		Audience: albClient}, clock.Clock(clk))
	if err != nil {
		t.Fatal(err)
	}
	return v, clk
}

func (k *albKeys) token(kid string) string {
	return albToken(k.key, kid, albSigner, albClaims())
}

// While a key is being fetched, a request for a key already known
// does not wait for it.
func TestALBKnownKeyDoesNotWaitForAnotherFetch(t *testing.T) {
	k := newALBKeys(t)
	k.hold[albOtherKID] = true
	v, clk := k.verifier(t)
	if _, err := v.verify(context.Background(), k.token(albKID)); err != nil {
		t.Fatal(err)
	}
	clk.add(2 * time.Second)
	go func() { _, _ = v.verify(context.Background(), k.token(albOtherKID)) }()
	for kid := range k.arrived {
		if kid == albOtherKID {
			break
		}
	}
	done := make(chan error, 1)
	go func() {
		_, err := v.verify(context.Background(), k.token(albKID))
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("a known key was refused: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a known key waited for a fetch of another")
	}
}

// Many requests for one new key share one fetch and all succeed.
func TestALBConcurrentRequestsShareOneFetch(t *testing.T) {
	k := newALBKeys(t)
	k.hold[albKID] = true
	v, _ := k.verifier(t)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := v.verify(context.Background(), k.token(albKID))
			errs <- err
		}()
	}
	<-k.arrived
	time.Sleep(200 * time.Millisecond)
	close(k.release)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("a request that shared the fetch failed: %v", err)
		}
	}
	if n := k.hits.Load(); n != 1 {
		t.Fatalf("the key was fetched %d times, want 1", n)
	}
}

// Only UUID-shaped key IDs are fetched: AWS names its keys so, and the
// ID is put in a URL.
func TestALBFetchesOnlyUUIDKeyIDs(t *testing.T) {
	k := newALBKeys(t)
	v, _ := k.verifier(t)
	for _, kid := range []string{"k1", "abcd-efgh", "../x", "",
		strings.Repeat("a", 64), albKID + "0", albKID + "/x",
		strings.ToUpper(albKID[:35]) + "g"} {
		if _, err := v.verify(context.Background(), k.token(kid)); err == nil {
			t.Errorf("key ID %q was accepted", kid)
		}
	}
	if n := k.hits.Load(); n != 0 {
		t.Fatalf("%d fetches for key IDs that are not UUIDs", n)
	}
	if _, err := v.verify(context.Background(),
		k.token(strings.ToUpper(albKID))); err != nil {
		t.Fatalf("an upper-case UUID was refused: %v", err)
	}
}

// The signer is not enough, and nor is the issuer when two authenticate
// rules share a provider: the client ID has to be the configured one.
func TestALBPinsTheClient(t *testing.T) {
	k := newALBKeys(t)
	for _, o := range []ProxyOptions{
		{KeyURL: k.srv.URL + "/{kid}", Signer: albSigner},
		{KeyURL: k.srv.URL + "/{kid}", Signer: albSigner,
			Issuer: "https://idp.example.com"},
	} {
		if _, err := newALBVerifier(o, clock.Clock(&moveClock{})); err ==
			nil {
			t.Errorf("a verifier with no audience was built: %+v", o)
		}
	}
	v, _ := k.verifier(t)
	head := func(client, iss string) string {
		return albSign(k.key, map[string]any{"typ": "JWT", "kid": albKID,
			"alg": "ES256", "iss": iss, "client": client,
			"signer": albSigner}, albClaims())
	}
	if _, err := v.verify(context.Background(),
		head(albClient, "https://idp.example.com")); err != nil {
		t.Fatalf("the pinned client was refused: %v", err)
	}
	for name, tok := range map[string]string{
		"another client": head("client-2", "https://idp.example.com"),
		"no client":      head("", "https://idp.example.com"),
		"another issuer": head(albClient, "https://other.example.net"),
	} {
		if _, err := v.verify(context.Background(), tok); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// uuidKid is the n-th made-up key ID of a spray.
func uuidKid(n int) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", n)
}

// Fetches run at most albMaxFetches at a time, and callers beyond the
// queue are turned away at once instead of piling up.
func TestALBFetchesAreCappedAndTheQueueIsBounded(t *testing.T) {
	k := newALBKeys(t)
	total := albMaxFetches + albMaxWaiting + 12
	for n := 0; n < total; n++ {
		k.hold[uuidKid(n)] = true
	}
	v, _ := k.verifier(t)
	turnedAway := make(chan error, total)
	for n := 0; n < total; n++ {
		go func() {
			_, err := v.verify(context.Background(), k.token(uuidKid(n)))
			turnedAway <- err
		}()
	}
	early := 0
	deadline := time.After(3 * time.Second)
	for early < 12 {
		select {
		case <-turnedAway:
			early++
		case <-deadline:
			t.Fatalf("only %d callers were turned away, want 12", early)
		}
	}
	if got := k.hits.Load(); int(got) > albMaxFetches {
		t.Fatalf("%d fetches under way, at most %d", got, albMaxFetches)
	}
}

// A stream of made-up key IDs must not keep a real new key (after a
// restart, or when AWS rotates) from being fetched.
func TestALBSprayDoesNotStarveANewKey(t *testing.T) {
	k := newALBKeys(t)
	k.delay = 5 * time.Millisecond
	k.only = albKID
	v, _ := k.verifier(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for w := 0; w < 16; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := w * 1000000; ; n++ {
				select {
				case <-stop:
					return
				default:
				}
				_, _ = v.verify(context.Background(), k.token(uuidKid(n)))
			}
		}()
	}
	defer func() { close(stop); wg.Wait() }()
	deadline := time.Now().Add(8 * time.Second)
	for {
		_, err := v.verify(context.Background(), k.token(albKID))
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the real key was not fetched under a spray: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestALBFailedKeysEvictTheOldestNotEverything(t *testing.T) {
	clk := &moveClock{at: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	v := &albVerifier{now: clk, failed: map[string]time.Time{}}
	v.noteFailure("real")
	for n := 0; n < 3*maxALBFailed; n++ {
		clk.add(time.Millisecond)
		v.noteFailure(fmt.Sprintf("forged-%d", n))
	}
	if len(v.failed) > maxALBFailed {
		t.Fatalf("%d failed keys kept, bound is %d",
			len(v.failed), maxALBFailed)
	}
	if _, ok := v.failed["forged-"+fmt.Sprint(3*maxALBFailed-1)]; !ok {
		t.Fatal("the newest failure was not kept")
	}
	clk.add(2 * albKeyBackoff)
	v.noteFailure("later")
	if len(v.failed) != 1 {
		t.Fatalf("expired entries were kept: %d", len(v.failed))
	}
}
