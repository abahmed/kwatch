//go:build browser

package dashboard

import (
	"strings"
	"testing"
)

// The kwatch page says where its replicas run, and says it plainly when
// every replica runs in one zone.
func TestBrowserHealthShowsTheReplicaZones(t *testing.T) {
	warning := "All 2 replicas run in zone eu-west-1b, the cluster's " +
		"only zone; a zone outage stops kwatch."
	cases := []struct {
		standbys map[string]any
		want     string
		not      string
	}{
		{map[string]any{"configured": 1, "synced": 1,
			"zones": []string{"eu-west-1a", "eu-west-1b"}},
			"eu-west-1a, eu-west-1b", "zone outage"},
		{map[string]any{"configured": 1, "synced": 1,
			"zones": []string{"eu-west-1b"}, "warning": warning},
			warning, ""},
		{map[string]any{"configured": 1, "synced": 0}, "", "Zones"},
	}
	for _, c := range cases {
		st := spotStatus("", 0, 0)
		st["kwatch"].(map[string]any)["standbys"] = c.standbys
		page := seeSpot(t, st)
		if c.want != "" && !strings.Contains(page, c.want) {
			t.Errorf("page lacks %q", c.want)
		}
		if c.not != "" && strings.Contains(page, c.not) {
			t.Errorf("page has %q", c.not)
		}
	}
}
