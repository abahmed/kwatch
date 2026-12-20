package dashboard

import (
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

func newThrottle(clk *moveClock) *ssoAuth {
	return &ssoAuth{now: clock.Clock(clk), seen: map[string]time.Time{}}
}

// A flood of different refusals neither wipes what the table
// remembers (so one person's repeat stays one line) nor fills the log.
func TestRefusalThrottleSurvivesAFloodOfOthers(t *testing.T) {
	logs := captureLog(t)
	clk := &moveClock{at: ssoNow}
	s := newThrottle(clk)
	r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	s.auditRefusedOnce(r, "bob@example.com", "no rule")
	for i := 0; i < 5*maxSeenRefusals; i++ {
		s.auditRefusedOnce(r, "",
			fmt.Sprintf("the assertion did not verify: junk %d", i))
	}
	lines := strings.Count(logs.String(), "dashboard sign-in refused")
	if lines > maxRefusalsPerMinute {
		t.Fatalf("%d refusal lines in a minute, at most %d", lines,
			maxRefusalsPerMinute)
	}
	key := "refused\x00bob@example.com\x00no rule"
	if s.firstWithin(key, time.Minute) {
		t.Fatal("the flood made the table forget a person it knew")
	}
	if len(s.seen) > maxSeenRefusals {
		t.Fatalf("the table holds %d keys", len(s.seen))
	}
	clk.add(2 * time.Minute)
	if !s.firstWithin(key, time.Minute) {
		t.Fatal("a refusal is not logged again a minute later")
	}
	s.auditRefusedOnce(r, "carol@example.com", "no rule")
	mustContain(t, logs.String(), "carol@example.com")
}

// A discovery that is slow is run once for everyone who asks, and
// nothing waits on a lock while it runs.
func TestOIDCDiscoveryIsSharedAndHoldsNoLock(t *testing.T) {
	var hits atomic.Int32
	arrived := make(chan struct{}, 16)
	release := make(chan struct{})
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			arrived <- struct{}{}
			<-release
			fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":`+
				`"%s/a","token_endpoint":"%s/t","jwks_uri":"%s/k"}`,
				srv.URL, srv.URL, srv.URL, srv.URL)
		}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	o := newOIDCAuth(OIDCOptions{Issuer: srv.URL, ClientID: "c"}, ssoClock())
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := o.discover(t.Context()); err != nil {
				t.Errorf("discover: %v", err)
			}
		}()
	}
	<-arrived
	checked := make(chan struct{})
	go func() {
		_, _ = o.known()
		close(checked)
	}()
	select {
	case <-checked:
	case <-time.After(3 * time.Second):
		t.Fatal("a lock is held while discovery runs")
	}
	time.Sleep(200 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := hits.Load(); n != 1 {
		t.Fatalf("discovery ran %d times for 5 callers, want 1", n)
	}
}
