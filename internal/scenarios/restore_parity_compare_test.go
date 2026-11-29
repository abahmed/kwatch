package scenarios

import (
	"fmt"
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// Kinds of divergence between a restored run and the uninterrupted one.
const (
	// divergeOpen: an incident is open at the end in one run only.
	divergeOpen = "open"
	// divergeMembers: the same root holds other failures.
	divergeMembers = "membership"
	divergeTier    = "tier"
	divergeState   = "state"
	// divergeCause: another cause, rule or confidence level.
	divergeCause = "cause"
	// divergeMessages: people were told something else after the cut.
	divergeMessages = "messages"
	// divergePrefix: the first session told people something else
	// before the cut, which only a harness fault explains.
	divergePrefix = "prefix"
)

// divergence is one difference, with what differs.
type divergence struct {
	kind   string
	detail string
}

// openIncident is an incident open at the end of a run, as compared.
type openIncident struct {
	root, state, tier, cause, members string
}

// openIncidents are the incidents a run ends with open, by root.
func openIncidents(result replay.Result) map[string][]openIncident {
	out := map[string][]openIncident{}
	for _, p := range result.Incidents {
		if p.State == incident.Resolved || p.SupersededBy != "" {
			continue
		}
		root := p.Root.String()
		out[root] = append(out[root], openIncident{
			root: root, state: p.State.String(), tier: p.Tier.String(),
			cause: causeLine(p), members: memberLine(p),
		})
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool {
			return list[i].members < list[j].members
		})
	}
	return out
}

// causeLine is the stated cause: its root, rule and confidence level.
func causeLine(p incident.Incident) string {
	if p.Cause == nil {
		return "none"
	}
	return fmt.Sprintf("%s by %s at %s", p.Cause.Root, p.Cause.Rule,
		scorecard.ConfidenceLevel(p.Cause.Score))
}

func memberLine(p incident.Incident) string {
	keys := make([]string, 0, len(p.Members))
	for key := range p.Members {
		keys = append(keys, key.Entity.String()+":"+key.Reason)
	}
	sort.Strings(keys)
	return strings.Join(keys, " ")
}

// compareOpen compares the incidents both runs end with open.
func compareOpen(want, got map[string][]openIncident) []divergence {
	roots := map[string]bool{}
	for root := range want {
		roots[root] = true
	}
	for root := range got {
		roots[root] = true
	}
	var out []divergence
	for _, root := range sortedKeys(roots) {
		w, g := want[root], got[root]
		if len(w) != len(g) {
			out = append(out, divergence{divergeOpen, fmt.Sprintf(
				"%s open %d times, restored %d", root, len(w), len(g))})
			continue
		}
		for i := range w {
			out = append(out, compareIncident(w[i], g[i])...)
		}
	}
	return out
}

func compareIncident(w, g openIncident) []divergence {
	var out []divergence
	field := func(kind, want, got string) {
		if want != got {
			out = append(out, divergence{kind, fmt.Sprintf(
				"%s: %s, restored %s", w.root, want, got)})
		}
	}
	field(divergeMembers, "["+w.members+"]", "["+g.members+"]")
	field(divergeTier, w.tier, g.tier)
	field(divergeState, w.state, g.state)
	field(divergeCause, w.cause, g.cause)
	return out
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
