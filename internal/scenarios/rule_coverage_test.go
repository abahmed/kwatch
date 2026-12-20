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
)

var updateRuleCoverage = flag.Bool("update-rule-coverage", false,
	"rewrite testdata/rule_coverage.txt and rule_coverage_gaps.txt")

var (
	ruleCoveragePath = filepath.Join("testdata", "rule_coverage.txt")
	ruleGapsPath     = filepath.Join("testdata", "rule_coverage_gaps.txt")
)

// tally is where one rule or reason showed up across the scenarios.
type tally struct {
	wins, losses, strong, weak []string
}

func (t tally) fired() bool { return len(t.wins)+len(t.losses) > 0 }

// negatives counts the scenarios that hold a look-alike off the key.
func (t tally) negatives() int { return len(t.weak) }

// tallies folds the scenarios' marks into one tally per key.
func tallies(firings []firing) map[string]tally {
	out := map[string]tally{}
	for _, f := range firings {
		for key, m := range f.marks {
			t := out[key]
			if m&markWin != 0 {
				t.wins = append(t.wins, f.name)
			}
			if m&markLoss != 0 {
				t.losses = append(t.losses, f.name)
			}
			if m&markStrong != 0 {
				t.strong = append(t.strong, f.name)
			}
			if m&markWeak != 0 {
				t.weak = append(t.weak, f.name)
			}
			out[key] = t
		}
	}
	return out
}

// coverageKeys lists every key the gates judge, rules then reasons.
func coverageKeys(rules, reasons []string, seen map[string]tally) []string {
	keys := map[string]bool{}
	for _, r := range rules {
		keys["rule/"+r] = true
	}
	for _, r := range reasons {
		keys["reason/"+r] = true
	}
	for key := range seen {
		if strings.HasPrefix(key, "rule/") {
			keys[key] = true
		}
	}
	return sortedNames(keys)
}

// coverageGaps lists the gaps of the coverage gates: a key no scenario
// has told as the cause, and a key no scenario holds a look-alike off.
func coverageGaps(keys []string, seen map[string]tally) []string {
	var gaps []string
	for _, key := range keys {
		t := seen[key]
		if len(t.wins) == 0 {
			gaps = append(gaps, "no-win "+key)
		}
		if t.negatives() == 0 {
			gaps = append(gaps, "no-negative "+key)
		}
	}
	return gaps
}

// gapDiff compares the gaps found with the list committed: a new gap is
// a rule or reason with no scenario behind it, and a listed gap that is
// closed must come off the list.
func gapDiff(found, known []string) (added, closed []string) {
	for _, g := range found {
		if !slices.Contains(known, g) {
			added = append(added, g)
		}
	}
	for _, g := range known {
		if !slices.Contains(found, g) {
			closed = append(closed, g)
		}
	}
	return added, closed
}

const gapsHeader = "# Rules and detector reasons that no labelled " +
	"scenario pins down yet.\n# no-win: never the told cause (or never " +
	"fired). no-negative: no scenario holds a look-alike off it.\n# The " +
	"list only shrinks: close a gap with a scenario, then regenerate:\n#\n" +
	"#\tgo test ./internal/scenarios -run TestRuleCoverageGaps " +
	"-update-rule-coverage\n"

func readGaps() ([]string, error) {
	data, err := os.ReadFile(ruleGapsPath)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" &&
			!strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out, nil
}

// TestRuleCoverageGaps holds the rule and reason coverage: every rule
// and detector reason is the told cause of some scenario and has a
// look-alike scenario that must not blame it. Gaps that exist today are
// listed; a new gap fails, and so does a listed gap that is closed.
func TestRuleCoverageGaps(t *testing.T) {
	firings := scenarioFirings(t)
	seen := tallies(firings)
	keys := coverageKeys(ruleUniverse(t), reasonUniverse(), seen)
	gaps := coverageGaps(keys, seen)
	if *updateRuleCoverage {
		writeCoverage(t, keys, seen, gaps)
		return
	}
	known, err := readGaps()
	if err != nil {
		t.Fatalf("%v; create it with -update-rule-coverage", err)
	}
	added, closed := gapDiff(gaps, known)
	for _, g := range added {
		t.Errorf("new coverage gap: %s; add a scenario that "+
			"exercises it", g)
	}
	for _, g := range closed {
		t.Errorf("gap closed: %s; remove it from %s", g, ruleGapsPath)
	}
}

func writeCoverage(
	t *testing.T, keys []string, seen map[string]tally, gaps []string,
) {
	t.Helper()
	text := gapsHeader + strings.Join(gaps, "\n") + "\n"
	if err := os.WriteFile(ruleGapsPath, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	table := renderCoverage(keys, seen)
	if err := os.WriteFile(ruleCoveragePath, []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
}

// renderCoverage is the coverage table: per key how many scenarios it
// won, fired in and lost, and held it off, with one example of each.
// It is generated for people to read; no test compares it.
func renderCoverage(keys []string, seen map[string]tally) string {
	var b strings.Builder
	b.WriteString("# Rule and reason coverage over the labelled " +
		"scenarios. Generated, not compared: see rule_coverage_gaps.txt.\n" +
		"# key  wins lost strong-negatives weak-negatives  | " +
		"example win | example negative\n")
	var dead []string
	for _, key := range keys {
		t := seen[key]
		if !t.fired() {
			dead = append(dead, key)
		}
		fmt.Fprintf(&b, "%s %d %d %d %d | %s | %s\n", key, len(t.wins),
			len(t.losses), len(t.strong), len(t.weak), first(t.wins),
			first(append(slices.Clone(t.strong), t.weak...)))
	}
	sort.Strings(dead)
	return "# never fired: " + strings.Join(dead, " ") + "\n" + b.String()
}

func first(names []string) string {
	if len(names) == 0 {
		return "-"
	}
	return names[0]
}
