package scenarios

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
)

var ruleSignatures = flag.String("rule-signatures", "",
	"write what each scenario was told (pass, rule, level) to this file")

// signatures renders one line per scenario: whether it met its label and
// the rule and level of the cause told for each expected root. Two runs'
// signatures differ exactly where a change moved a scenario, whether or
// not a gate noticed. It is how a mutation of a rule is judged: a mutant
// no scenario changes is a rule condition nothing pins down.
func signatures(firings []firing) string {
	var b strings.Builder
	for _, f := range firings {
		roots := make([]string, 0, len(f.told))
		for root := range f.told {
			roots = append(roots, root)
		}
		sort.Strings(roots)
		fmt.Fprintf(&b, "%s pass=%t", f.name, f.passed)
		for _, root := range roots {
			fmt.Fprintf(&b, " %s=%s/%s", root, f.told[root],
				f.levels[root])
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// TestRuleSignatures writes the signatures when -rule-signatures names
// a file; otherwise it only checks the replays could be collected.
func TestRuleSignatures(t *testing.T) {
	firings := scenarioFirings(t)
	if *ruleSignatures == "" {
		return
	}
	text := signatures(firings)
	if err := os.WriteFile(*ruleSignatures, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
