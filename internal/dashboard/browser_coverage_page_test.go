//go:build browser

package dashboard

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// coverageGap is one refused kind of an /api/coverage answer; rule
// false leaves its role rule out, as for a kind named like a
// credential.
func coverageGap(kind string, optional, rule bool) map[string]any {
	g := map[string]any{"kind": kind, "reason": "permission_denied",
		"optional": optional}
	if rule {
		resource, group, _ := strings.Cut(kind, ".")
		g["rule"] = map[string]any{"apiGroups": []string{group},
			"resources": []string{resource},
			"verbs":     []string{"list", "watch"}}
	}
	return g
}

// coveragePage opens /kwatch with 54 kinds watched and 180 refused, of
// which blocked are kinds kwatch's checks need, and answers what the
// page says about them.
func coveragePage(t *testing.T, blocked int) coverageSeen {
	t.Helper()
	status := healthStatus(healthOpts{memory: 0.4})
	status["kwatch"].(map[string]any)["coverage"] = map[string]any{
		"watched": 54, "synced": 54, "total": 234, "unreadable": 180,
		"optional": 180 - blocked, "allNamespaces": true, "namespaces": 24,
		"syncedAt": isoAgo(time.Hour)}
	gaps := []map[string]any{
		coverageGap("accesspolicies.example.com", true, true),
		coverageGap("authcodes.example.com", true, false),
		coverageGap("widgets.example.com", true, true)}
	if blocked > 0 {
		gaps = append([]map[string]any{coverageGap(
			"priorityclasses.scheduling.k8s.io", false, true)}, gaps...)
	}
	cov := map[string]any{"syncedAt": isoAgo(time.Hour),
		"discoveryComplete": true,
		"namespaces":        map[string]any{"all": true, "watched": 24},
		"kinds": map[string]any{"watched": 54, "synced": 54,
			"unreadable": gaps, "optional": 180 - blocked},
		"kindTotals": map[string]any{"unreadable": 180,
			"optional": 180 - blocked}}
	srv := stubAPIServer(t, map[string]any{"/api/status": status,
		"/api/coverage": cov})
	var seen coverageSeen
	if err := json.Unmarshal([]byte(healthText(t, srv, 1280,
		coverageScript)), &seen); err != nil {
		t.Fatal(err)
	}
	return seen
}

const coverageScript = `(() => JSON.stringify({
  say: document.querySelector(".ov-say").textContent,
  card: (document.querySelector(".kp-stats") || {}).textContent || "",
  cov: document.querySelector("#cov").textContent,
  perm: document.querySelector('[data-check="Permissions complete"]').className
}))()`

type coverageSeen struct {
	Say, Card, Cov, Perm string
}

// A least-privilege install, whose role leaves custom resources out on
// purpose, doesn't look broken: the refused kinds are counted as
// optional, the permissions check is done, the words don't say "all
// read" beside kinds that can't be read, and the rules say how many
// kinds they cover.
func TestBrowserCoverageOptionalKindsAreNotAFault(t *testing.T) {
	seen := coveragePage(t, 0)
	if seen.Say != "kwatch is working normally" {
		t.Errorf("headline = %q", seen.Say)
	}
	if !strings.Contains(seen.Perm, "is-done") {
		t.Errorf("permissions check = %q", seen.Perm)
	}
	for _, text := range []string{seen.Card, seen.Cov} {
		if strings.Contains(text, "blocked") ||
			!strings.Contains(text, "180 optional, not in kwatch's role") {
			t.Errorf("counts = %q", text)
		}
	}
	for _, want := range []string{
		"54 watched, all of them read",
		"The default role (rbac.mode=least-privilege) leaves them out",
		"First full read of the cluster finished",
		"kwatch follows changes live since then",
		"Permission to add (optional)",
		"These rules cover 2 of the 180 kinds kwatch can't read.",
		"Kinds named like credentials get no rule",
		"The others aren't listed here"} {
		if !strings.Contains(seen.Cov, want) {
			t.Errorf("details lack %q: %q", want, seen.Cov)
		}
	}
	for _, bad := range []string{"all read ·", "\"get\"", "Can't read"} {
		if strings.Contains(seen.Cov, bad) {
			t.Errorf("details show %q: %q", bad, seen.Cov)
		}
	}
}

// A refused kind the checks need still says what is wrong.
func TestBrowserCoverageNeededKindsStayBlocked(t *testing.T) {
	seen := coveragePage(t, 2)
	if seen.Say == "kwatch is working normally" {
		t.Errorf("headline = %q", seen.Say)
	}
	if !strings.Contains(seen.Perm, "is-todo") {
		t.Errorf("permissions check = %q", seen.Perm)
	}
	if !strings.Contains(seen.Card, "2 blocked: can't be read") ||
		!strings.Contains(seen.Card, "178 optional") ||
		!strings.Contains(seen.Cov, "2 blocked: can't be read") {
		t.Errorf("counts = %q / %q", seen.Card, seen.Cov)
	}
	if strings.Contains(seen.Cov, "Permission to add (optional)") {
		t.Errorf("needed rules called optional: %q", seen.Cov)
	}
}
