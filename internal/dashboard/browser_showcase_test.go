//go:build browser

package dashboard

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/release"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/status"
)

// showcaseIncidents are the few realistic incidents of the README
// pictures: a bad deploy leads, an OOMKilled worker and an image pull
// failure follow, and some issues resolved this week. Test data only.
func showcaseIncidents(now time.Time) []incident.Incident {
	dep := func(ns, name string) inventory.EntityID {
		return inventory.CoreID(kube.KindDeployment, ns, name)
	}
	mk := func(id, ns, name string, ago time.Duration,
		mode detection.Mode, tier incident.Tier) incident.Incident {
		at := now.Add(-ago)
		return incident.Incident{ID: id, Root: dep(ns, name),
			State: incident.Open, Tier: tier, Mode: mode, Opened: at,
			Announced: at.Add(time.Minute)}
	}
	checkout := mk("inc-checkout", "shop", "checkout-api", 14*time.Minute,
		detection.ModeCrashLoop, incident.Page)
	checkout.Cause = &rootcause.CauseRecord{
		Root: checkout.Root, Score: 0.92, PreviousServed: true,
		RollbackRevision: "7",
		Summary: "checkout-api 2.14.0 crashes at start; 2.13.2 was " +
			"serving fine before the rollout.",
		Change: &inventory.Change{Entity: checkout.Root,
			At: now.Add(-16 * time.Minute), Actor: "kubectl",
			Revision: "8", Cause: "release checkout-api 2.14.0"},
		Proof: []rootcause.Proof{
			{Code: rootcause.ProofNewRevisionFails, Count: 8,
				Supports: true,
				Edits: []inventory.FieldChange{{
					Path:   "containers[app].image",
					Before: "registry.example.com/shop/checkout-api:2.13.2",
					After:  "registry.example.com/shop/checkout-api:2.14.0"}}},
			{Code: rootcause.ProofFailedAfterChange, Supports: true}}}
	checkout.Facts = []string{
		"panic: PAYMENT_GATEWAY_URL must be set",
		"goroutine 1 [running]: main.mustConfig(...)",
		"checkout-api exited with code 2; restarted 9 times in 14m"}
	checkout.Steps = []incident.FixStep{{
		Text: "Roll back to revision 7 (changes the cluster)",
		Command: "kubectl rollout undo deployment/checkout-api " +
			"-n shop --to-revision=7"}}
	worker := mk("inc-worker", "shop", "orders-worker", 52*time.Minute,
		detection.ModeOOMKilled, incident.Notify)
	worker.Steps = []incident.FixStep{{Text: "Raise the memory limit " +
		"above the 512Mi it is killed at",
		Command: "kubectl set resources deployment/orders-worker " +
			"-n shop --limits=memory=1Gi"}}
	worker.Facts = []string{"Container worker was OOMKilled 6 times " +
		"in 52m (limit 512Mi)"}
	pull := mk("inc-pull", "media", "thumbnailer", 3*time.Hour,
		detection.ModeImagePull, incident.Notify)
	pull.Facts = []string{"Back-off pulling image " +
		"registry.example.com/media/thumbnailer:3.2.1: not found"}
	out := []incident.Incident{checkout, worker, pull}
	for i, r := range []struct {
		ns, name string
		ago      time.Duration
		mode     detection.Mode
		fix      incident.Fix
	}{
		{"shop", "cart-api", 26 * time.Hour, detection.ModeCrashLoop,
			incident.FixRollback},
		{"data", "report-cron", 2 * 24 * time.Hour,
			detection.ModeOOMKilled, incident.FixConfig},
		{"media", "uploader", 3 * 24 * time.Hour,
			detection.ModeImagePull, incident.FixChange},
		{"shop", "search-api", 5 * 24 * time.Hour, detection.ModeProbe,
			incident.FixNone},
	} {
		it := mk(fmt.Sprintf("inc-done-%d", i), r.ns, r.name, r.ago,
			r.mode, incident.Notify)
		it.State = incident.Resolved
		it.Resolved = it.Opened.Add(11 * time.Minute)
		it.Fix = r.fix
		out = append(out, it)
	}
	return out
}

// showcaseReleases is the release behind the lead incident.
func showcaseReleases(now time.Time) *releaseBook {
	after := 9.0
	return &releaseBook{book: release.Book{Records: []release.Record{
		{ID: "shop/checkout-api@1", Kind: "deployment", Namespace: "shop",
			Name: "checkout-api", At: now.Add(-16 * time.Minute),
			Verdict: release.Failed, Ready: 3, Desired: 4,
			OldServing: true, Incident: "inc-checkout",
			Revision: "7", Actor: "kubectl",
			Images: []release.Image{{Container: "app",
				Before: "registry.example.com/shop/checkout-api:2.13.2",
				After:  "registry.example.com/shop/checkout-api:2.14.0"}},
			Detail: &release.Detail{RestartsAfter: &after,
				ErrorLine: "panic: PAYMENT_GATEWAY_URL must be set"}},
		{ID: "shop/orders-worker@1", Kind: "deployment", Namespace: "shop",
			Name: "orders-worker", At: now.Add(-9 * time.Hour),
			Verdict: release.Healthy, Ready: 3, Desired: 3,
			RolledOut: now.Add(-9*time.Hour + 2*time.Minute)},
	}}}
}

// showcaseServer is the dashboard of a named cluster with the
// showcase incidents and no alerts.
func showcaseServer() *Server {
	now := time.Now().UTC()
	items := showcaseIncidents(now)
	s := NewServer(Options{Token: testToken, Password: testPassword,
		Edition: "Pro", ChangeHistory: true,
		Self: Self{Namespace: "kwatch", Deployment: "kwatch"}},
		clock.Func(func() time.Time { return time.Now() }))
	s.SetIncidents(&fakeIncidents{items: items})
	s.SetStatus(func() status.Report {
		return status.Report{At: time.Now(), Cluster: "prod-eu-1"}
	})
	s.SetClusterNameSource("configured")
	s.SetDeliveryHealth(func() []ChannelHealth {
		return []ChannelHealth{{Channel: "slack", LastSuccess: now}}
	})
	browserSources(s, items)
	s.sources.releases.Store(showcaseReleases(now))
	return s
}

// TestBrowserShowcase saves the README pictures into KW_SHOTS: the
// Overview and the lead incident, at 1440x900, light and dark.
// Without KW_SHOTS it skips.
func TestBrowserShowcase(t *testing.T) {
	dir := os.Getenv("KW_SHOTS")
	if dir == "" {
		t.Skip("set KW_SHOTS to a folder to save screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, _ := browserSetup(t)
	srv := httptestServer(t, showcaseServer())
	pages := []struct{ name, path, ready string }{
		{"overview", "/", ".ov-say"},
		{"incident", "/issues/inc-checkout", ".d-tab"},
	}
	for _, theme := range shotThemes {
		tab, _ := browserTab(t, ctx)
		signInBrowser(t, tab, srv.URL)
		shotTheme(t, tab, theme)
		// Answer the browser-alerts bar once; it stays gone.
		err := chromedp.Do(tab, chromedp.EmulateViewport(1440, 900),
			chromedp.Navigate(srv.URL+"/"),
			chromedp.WaitVisible(chromedp.CSS("[data-ntf-ask-no]")),
			chromedp.Click("[data-ntf-ask-no]"))
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range pages {
			err := chromedp.Do(tab, chromedp.EmulateViewport(1440, 900),
				chromedp.Navigate(srv.URL+p.path),
				chromedp.WaitVisible(chromedp.CSS(p.ready)),
				settleFonts(), chromedp.Sleep(time.Second))
			if err != nil {
				t.Fatalf("%s: %v", p.name, err)
			}
			save(t, tab, filepath.Join(dir,
				fmt.Sprintf("%s-%s.png", p.name, theme)), false)
		}
	}
}

// httptestServer serves s until the test ends.
func httptestServer(t *testing.T, s *Server) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv
}
