package scenarios

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// The ratchet holds only the scenarios it lists, so a labelled scenario
// added later is held to nothing until someone lists it. This file closes
// that gap: every labelled scenario is either pinned in ratchet.txt or
// named, with a reason, in ratchet_known_misses.txt.

var knownMissesPath = filepath.Join("testdata", "ratchet_known_misses.txt")

// readKnownMisses loads the known-miss list as name to reason. Every line
// is "name reason"; comments and blank lines are skipped.
func readKnownMisses() (map[string]string, error) {
	data, err := os.ReadFile(knownMissesPath)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, ok := strings.Cut(line, " ")
		if !ok || strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s line %d: want \"name reason\", "+
				"got %q", knownMissesPath, n+1, line)
		}
		out[name] = strings.TrimSpace(reason)
	}
	return out, nil
}

// coverageProblems checks the labelled verdicts against the two lists.
func coverageProblems(
	pinned []ratchetEntry, misses map[string]string, verdicts []verdict,
) []string {
	listed := map[string]bool{}
	for _, entry := range pinned {
		listed[entry.name] = true
	}
	var out []string
	seen := map[string]bool{}
	for _, v := range verdicts {
		name := v.expect.Name
		seen[name] = true
		_, missed := misses[name]
		switch {
		case listed[name] && missed:
			out = append(out, name+" is in both ratchet.txt and the "+
				"known-miss list: remove it from the known misses")
		case missed && len(v.problems()) == 0:
			out = append(out, name+" now passes: move it to ratchet.txt "+
				"(go test ./internal/scenarios -run TestScenarioRatchetHolds"+
				" -update-ratchet) and delete its known-miss line")
		case !listed[name] && !missed:
			out = append(out, name+" is in neither ratchet.txt nor the "+
				"known-miss list: pin it if it passes, else list it with "+
				"a reason in ratchet_known_misses.txt")
		}
	}
	for name := range misses {
		if !seen[name] {
			out = append(out, name+" is in the known-miss list but not "+
				"in the library: remove it")
		}
	}
	sort.Strings(out)
	return out
}

// TestEveryLabelledScenarioIsPinnedOrKnownMiss keeps the ratchet from
// silently skipping scenarios, and keeps the known-miss list shrinking.
func TestEveryLabelledScenarioIsPinnedOrKnownMiss(t *testing.T) {
	pinned, err := readRatchet()
	if err != nil {
		t.Fatal(err)
	}
	misses, err := readKnownMisses()
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range coverageProblems(pinned, misses,
		labelledVerdicts(t)) {
		t.Error(problem)
	}
}
