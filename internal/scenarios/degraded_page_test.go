package scenarios

import (
	"testing"

	"github.com/abahmed/kwatch/internal/replay"
)

// pagedWhenBlind are scenarios whose rows hold their cause back when a
// kind is unreadable, with the family that hides it. The loudest tier
// of the replay must not fall: a webhook that cannot be called blocks
// creates whoever the unreadable kind may blame.
var pagedWhenBlind = []struct{ name, family string }{
	{"webhook-backend-evicted-cannot-return", "forbidden-service"},
	{"networkpolicy-blocks-api-server-to-webhook-backend",
		"forbidden-service"},
	{"kube-proxy-not-syncing-one-node", "forbidden-events"},
	{"kube-proxy-one-node-crash", "forbidden-events"},
	{"node-cni-agent-saturated-by-connections", "forbidden-events"},
	{"metrics-api-hpas", "forbidden-endpointslice"},
}

// loudest is the highest tier any decision or incident of the replay
// reached.
func loudest(r replay.Result) int {
	best := 0
	for _, d := range r.Decisions {
		best = max(best, int(d.Incident.Tier))
	}
	for _, p := range r.Incidents {
		best = max(best, int(p.Tier))
	}
	return best
}

func TestHiddenUpstreamKeepsTheLoudestTier(t *testing.T) {
	t.Parallel()
	for _, s := range restoreScenarios(t) {
		family := familyOf(s.name)
		if family == "" {
			continue
		}
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			log, e, base := replayScenario(t, s.dir, s.name)
			for _, d := range degradationsOf(log, e, base) {
				if d.family != family {
					continue
				}
				got, err := runDegraded(d)
				if err != nil {
					t.Fatal(err)
				}
				if loudest(got) < loudest(base) {
					t.Errorf("loudest tier %d -> %d", loudest(base),
						loudest(got))
				}
			}
		})
	}
}

func familyOf(name string) string {
	for _, c := range pagedWhenBlind {
		if c.name == name {
			return c.family
		}
	}
	return ""
}
