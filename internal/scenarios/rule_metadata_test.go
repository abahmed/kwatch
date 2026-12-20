package scenarios

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

var updateRuleMetadata = flag.Bool("update-rule-metadata", false,
	"rewrite testdata/rule_metadata_known.txt")

var ruleMetadataKnownPath = filepath.Join("testdata",
	"rule_metadata_known.txt")

// ruleMeta is what a root-cause rule declares and what proves it. The
// kinds and the evidence are read from the row's definition in the
// propagation table; the pins and the look-alikes are read from the
// pinned scenarios (ratchet.txt) that replay with a passing verdict.
type ruleMeta struct {
	name string
	// kinds are the entity kinds the rule blames.
	kinds []string
	// evidence are the failure modes it reads, and signals it needs.
	evidence []string
	// reasons are the detector reasons those modes cover.
	reasons []string
	// pins are the pinned scenarios where it is the stated cause.
	pins []string
	// lookalikes are the pinned scenarios where it fired or was a
	// candidate but the label held it off.
	lookalikes []string
}

// problems lists what the rule still lacks, as "item rule" gap lines.
func (m ruleMeta) problems() []string {
	var out []string
	for _, c := range []struct {
		missing bool
		item    string
	}{
		{len(m.kinds) == 0, "no-kind"},
		{len(m.evidence) == 0, "no-evidence"},
		{len(m.pins) == 0, "no-pin"},
		{len(m.lookalikes) == 0, "no-lookalike"},
	} {
		if c.missing {
			out = append(out, c.item+" rule/"+m.name)
		}
	}
	return out
}

// declared reads what a table row blames and which evidence it reads.
// A self row blames the failing entity on its own findings.
func declared(name string, rows []explain.Row) (kinds, evidence []string) {
	if name == explain.RuleSelf {
		return []string{"self"}, []string{"own-findings"}
	}
	k, e := map[string]bool{}, map[string]bool{}
	for _, row := range rows {
		if row.Name != name {
			continue
		}
		addKind(k, row.Cause)
		for _, mode := range row.Cause.Modes {
			e[string(mode)] = true
		}
		if row.Effect.Signal != "" {
			e["signal:"+string(row.Effect.Signal)] = true
		}
	}
	return sortedNames(k), sortedNames(e)
}

func addKind(into map[string]bool, side explain.Side) {
	kind := string(side.Kind)
	if kind == "" || side.Kind == inventory.Kind("") {
		return
	}
	if side.Group != "" && side.Group != explain.AnyGroup {
		kind = side.Group + "/" + kind
	}
	into[kind] = true
}

// reasonsOf lists the detector reasons the evidence modes cover.
func reasonsOf(evidence []string, modes []detection.ModeEntry) []string {
	found := map[string]bool{}
	for _, e := range evidence {
		for _, entry := range modes {
			if entry.Mode.Within(detection.Mode(e)) {
				for _, r := range entry.Reasons {
					found[r] = true
				}
			}
		}
	}
	return sortedNames(found)
}

// metadataOf joins the rows' declarations with the scenarios' proof.
func metadataOf(
	rules []string, rows []explain.Row, firings []firing,
	pinned map[string]bool, modes []detection.ModeEntry,
) []ruleMeta {
	out := make([]ruleMeta, 0, len(rules))
	for _, name := range rules {
		m := ruleMeta{name: name}
		m.kinds, m.evidence = declared(name, rows)
		m.reasons = reasonsOf(m.evidence, modes)
		for _, f := range firings {
			if !f.passed || !pinned[f.name] {
				continue
			}
			mark := f.marks["rule/"+name]
			if mark&markWin != 0 {
				m.pins = append(m.pins, f.name)
			}
			if mark&(markWeak|markStrong) != 0 {
				m.lookalikes = append(m.lookalikes, f.name)
			}
		}
		out = append(out, m)
	}
	return out
}

// metadataGaps flattens every rule's problems.
func metadataGaps(metas []ruleMeta) []string {
	var out []string
	for _, m := range metas {
		out = append(out, m.problems()...)
	}
	sort.Strings(out)
	return out
}

func pinnedSet(t testing.TB) map[string]bool {
	t.Helper()
	entries, err := readRatchet()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, e := range entries {
		out[e.name] = true
	}
	return out
}

const metadataHeader = "# Rules that do not yet declare and prove their " +
	"metadata (see rule_metadata_test.go).\n# no-kind / no-evidence: the " +
	"row names no cause kind or mode. no-pin: no pinned scenario\n# tells " +
	"it as the cause. no-lookalike: no pinned scenario holds a look-alike " +
	"off it.\n# The list only shrinks: close a gap, then regenerate:\n#\n" +
	"#\tgo test ./internal/scenarios -run TestRuleMetadata " +
	"-update-rule-metadata\n"

func readMetadataKnown() ([]string, error) {
	data, err := os.ReadFile(ruleMetadataKnownPath)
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

// TestRuleMetadata makes every root-cause rule declare what it blames
// and its evidence, and prove itself with a pinned scenario where it is
// the cause and one where a look-alike is held off. Gaps that exist
// today are listed; a new gap fails, and so does a listed gap that is
// closed.
func TestRuleMetadata(t *testing.T) {
	firings := scenarioFirings(t)
	seen := tallies(firings)
	rules := ruleUniverse(t)
	for key := range seen {
		if name, ok := strings.CutPrefix(key, "rule/"); ok {
			rules = append(rules, name)
		}
	}
	rules = sortedNames(toSet(rules))
	gaps := metadataGaps(metadataOf(rules, explain.Table(), firings,
		pinnedSet(t), detection.Modes()))
	if *updateRuleMetadata {
		text := metadataHeader + strings.Join(gaps, "\n") + "\n"
		if err := os.WriteFile(ruleMetadataKnownPath, []byte(text),
			0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	known, err := readMetadataKnown()
	if err != nil {
		t.Fatalf("%v; create it with -update-rule-metadata", err)
	}
	added, closed := gapDiff(gaps, known)
	for _, g := range added {
		t.Errorf("new rule metadata gap: %s; declare it in the row and "+
			"pin a scenario", g)
	}
	for _, g := range closed {
		t.Errorf("gap closed: %s; remove it from %s", g,
			ruleMetadataKnownPath)
	}
}

func toSet(names []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}
