package scenarios

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// metaKnownPath lists the scenario and relation pairs known to change
// the outcome today.
var metaKnownPath = filepath.Join("testdata", "metamorphic_known.txt")

const metaKnownHeader = "# Scenario and relation pairs where the " +
	"transformed run's verdict differs\n" +
	"# from the original's (seed 1). A line is \"scenario relation " +
	"first-difference\".\n" +
	"# See metamorphic_test.go; the list only shrinks.\n"

// metaKey names one scenario under one relation.
type metaKey struct{ scenario, relation string }

func (k metaKey) String() string { return k.scenario + " " + k.relation }

// readMetaKnown loads the list: the reason of each pair. A missing
// file is an error, as a list that is silently absent holds nothing.
func readMetaKnown() (map[metaKey]string, error) {
	file, err := os.Open(metaKnownPath)
	if err != nil {
		return nil, fmt.Errorf("%w; create it with: go test "+
			"./internal/scenarios -run TestMetamorphic "+
			"-update-metamorphic", err)
	}
	defer func() { _ = file.Close() }()
	out := map[metaKey]string{}
	scanner := bufio.NewScanner(file)
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, " ", 3)
		if len(fields) < 3 {
			return nil, fmt.Errorf("%s line %d: want \"scenario "+
				"relation reason\", got %q", metaKnownPath, n, line)
		}
		out[metaKey{fields[0], fields[1]}] = fields[2]
	}
	return out, scanner.Err()
}

// writeMetaKnown rewrites the list with the violations found. Lines of
// scenarios or relations the run did not cover are kept as they are.
func writeMetaKnown(
	t *testing.T, found map[metaKey]string, covered func(metaKey) bool,
) {
	t.Helper()
	known, err := readMetaKnown()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var lines []string
	for key, reason := range known {
		if !covered(key) {
			lines = append(lines, key.String()+" "+reason)
		}
	}
	for key, reason := range found {
		lines = append(lines, key.String()+" "+reason)
	}
	sort.Strings(lines)
	text := metaKnownHeader + strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(metaKnownPath, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// metaFailures lists what breaks the list's rules: a violation that is
// not listed, and (when stale is true) a listed pair that no longer
// violates or that is not a scenario.
func metaFailures(
	known map[metaKey]string, found map[metaKey]string,
	covered func(metaKey) bool, stale bool,
) []string {
	var out []string
	for _, key := range sortedMetaKeys(found) {
		if _, ok := known[key]; !ok {
			out = append(out, fmt.Sprintf("%s violates the relation: %s; "+
				"fix the engine, or list it in %s", key, found[key],
				metaKnownPath))
		}
	}
	if !stale {
		return out
	}
	for _, key := range sortedMetaKeys(known) {
		if _, ok := found[key]; !ok && covered(key) {
			out = append(out, key.String()+" no longer violates the "+
				"relation; remove it from "+metaKnownPath)
		}
	}
	return out
}

func sortedMetaKeys[V any](m map[metaKey]V) []metaKey {
	out := make([]metaKey, 0, len(m))
	for key := range m {
		out = append(out, key)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].String() < out[j].String()
	})
	return out
}
