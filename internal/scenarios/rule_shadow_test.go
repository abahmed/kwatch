package scenarios

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/rootcause"
)

var updateRuleShadowing = flag.Bool("update-rule-shadowing", false,
	"rewrite testdata/rule_shadowing.txt")

var ruleShadowingPath = filepath.Join("testdata", "rule_shadowing.txt")

// rulePair is two rules that competed for the same failures: both
// scored a candidate, one was told.
type rulePair struct{ win, lose string }

// rivalry is how a pair played out across the scenarios.
type rivalry struct {
	pair rulePair
	// scenarios held the contest and passed.
	scenarios []string
	// strong are the scenarios whose label forbids blaming the losing
	// side's root; weak are those whose label only names another root.
	strong, weak []string
	// closest is the smallest raw lead the winner had.
	closest float64
}

// pinned says the outcome is held by a label that names the loser.
func (r rivalry) pinned() bool { return len(r.strong) > 0 }

// risky: the contest is close somewhere and no label names the loser,
// so a small change in either rule's score could flip it unseen.
func (r rivalry) risky() bool {
	return !r.pinned() && r.closest < closeLead
}

// closeLead is the raw lead below which a contest can flip on a small
// change: a few scorer contributions, and the rival band (see
// rootcause.RivalMargin) with room.
const closeLead = 4 * rootcause.RivalMargin

// rivalries folds the contests of passing scenarios by rule pair. The
// rows of one root are not rivals of each other.
func rivalries(firings []firing) []rivalry {
	by := map[rulePair]*rivalry{}
	for _, f := range firings {
		if !f.passed {
			continue
		}
		for c, lead := range f.contests {
			pair := rulePair{c.win.rule, c.lose.rule}
			if pair.win == pair.lose {
				continue
			}
			r := by[pair]
			if r == nil {
				r = &rivalry{pair: pair, closest: lead}
				by[pair] = r
			}
			r.add(f, c, lead)
		}
	}
	out := make([]rivalry, 0, len(by))
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if len(a.scenarios) != len(b.scenarios) {
			return len(a.scenarios) > len(b.scenarios)
		}
		return a.pair.win+a.pair.lose < b.pair.win+b.pair.lose
	})
	return out
}

func (r *rivalry) add(f firing, c contest, lead float64) {
	if !slices.Contains(r.scenarios, f.name) {
		r.scenarios = append(r.scenarios, f.name)
	}
	r.closest = min(r.closest, lead)
	switch pin := f.pinned(c.lose.root); {
	case pin&markStrong != 0 && !f.expect.Quiet:
		r.strong = append(r.strong, f.name)
	case pin&markWeak != 0:
		r.weak = append(r.weak, f.name)
	}
}

// renderRivalries is the shadowing table, most contested pairs first.
func renderRivalries(rs []rivalry) string {
	var b strings.Builder
	b.WriteString("# Rules that competed for the same failures, most " +
		"contested first. Generated, not compared.\n# winner > loser  " +
		"scenarios strong-pins weak-pins closest-lead  [risky]\n")
	for _, r := range rs {
		mark := ""
		if r.risky() {
			mark = " RISKY"
		}
		fmt.Fprintf(&b, "%s > %s  %d %d %d %.2f%s\n", r.pair.win,
			r.pair.lose, len(r.scenarios), len(r.strong), len(r.weak),
			r.closest, mark)
	}
	return b.String()
}

// TestRuleShadowingTable reports which rules beat which: for each pair
// of rules that scored for the same failures, how many scenarios hold
// the contest, and whether any label names the loser (so the outcome is
// pinned). With -update-rule-shadowing it rewrites the table.
func TestRuleShadowingTable(t *testing.T) {
	text := renderRivalries(rivalries(scenarioFirings(t)))
	if *updateRuleShadowing {
		if err := os.WriteFile(ruleShadowingPath, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Log("\n" + text)
}
