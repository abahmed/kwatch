package scenarios

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var updateDegraded = flag.Bool("update-degraded", false,
	"rewrite testdata/degraded_known.txt with the violations found")

// degradedKnownPath lists the violations open today.
var degradedKnownPath = filepath.Join("testdata", "degraded_known.txt")

const degradedKnownHeader = "# Honesty violations under degraded " +
	"input that are open today.\n" +
	"# A line is \"scenario family kinds first-detail\". See " +
	"degraded_test.go; the list\n" +
	"# only shrinks: a new violation fails, and so does a listed one " +
	"that no longer\n" +
	"# happens.\n"

// degradedDetailMax bounds the detail of a list line.
const degradedDetailMax = 220

// degradedKnown is one line of the list.
type degradedKnown struct {
	kinds  []string
	detail string
}

// readDegradedKnown loads the committed list. A missing file is an
// error, as a list that is silently absent holds nothing.
func readDegradedKnown() (map[string]degradedKnown, error) {
	data, err := os.ReadFile(degradedKnownPath)
	if err != nil {
		return nil, fmt.Errorf("%w; create it with: "+
			"KWATCH_DEGRADED=full go test ./internal/scenarios -run "+
			"TestDegradedInputsStayHonest -update-degraded", err)
	}
	out := map[string]degradedKnown{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.SplitN(line, " ", 4)
		if len(f) < 4 {
			return nil, fmt.Errorf("%s line %d: want \"scenario "+
				"family kinds detail\", got %q", degradedKnownPath, n,
				line)
		}
		out[f[0]+" "+f[1]] = degradedKnown{
			kinds: strings.Split(f[2], ","), detail: f[3]}
	}
	return out, scanner.Err()
}

// degradedKindsOf lists the kinds of hits, sorted and once each.
func degradedKindsOf(hits []degradedHit) []string {
	set := map[string]bool{}
	for _, h := range hits {
		set[h.kind] = true
	}
	return sortedSet(set)
}

// degradedLine renders one list line; the detail stays on one line.
func degradedLine(key string, kinds []string, detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	if len(detail) > degradedDetailMax {
		detail = detail[:degradedDetailMax] + "..."
	}
	return key + " " + strings.Join(kinds, ",") + " " + detail
}

// writeDegradedKnown rewrites the list with the violations found in the
// sample. The lines of scenarios outside the sample are kept.
func writeDegradedKnown(
	t *testing.T, found map[string][]degradedHit, sampled []restoreScenario,
) {
	t.Helper()
	known, err := readDegradedKnown()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	inSample := map[string]bool{}
	for _, s := range sampled {
		inSample[s.name] = true
	}
	var lines []string
	for key, k := range known {
		if !inSample[strings.Fields(key)[0]] {
			lines = append(lines, degradedLine(key, k.kinds, k.detail))
		}
	}
	for key, hits := range found {
		lines = append(lines, degradedLine(key,
			degradedKindsOf(hits), hits[0].detail))
	}
	sort.Strings(lines)
	text := degradedKnownHeader + strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(degradedKnownPath, []byte(text),
		0o600); err != nil {
		t.Fatal(err)
	}
}

// degradedFailures lists what breaks the list's rules: a violation
// without its line, or of a kind its line does not name; a listed one
// that no longer happens in a kind its line names; a listed name that is
// not a scenario. Listed scenarios outside the sample are not checked.
func degradedFailures(
	known map[string]degradedKnown, found map[string][]degradedHit,
	sampled, all []restoreScenario,
) []string {
	var out []string
	exists := map[string]bool{}
	for _, s := range all {
		exists[s.name] = true
	}
	inSample := map[string]bool{}
	for _, s := range sampled {
		inSample[s.name] = true
	}
	keys := map[string]bool{}
	for key := range known {
		keys[key] = true
		if !exists[strings.Fields(key)[0]] {
			out = append(out, key+" is not a scenario; remove it "+
				"from "+degradedKnownPath)
		}
	}
	for key := range found {
		keys[key] = true
	}
	for _, key := range sortedSet(keys) {
		if inSample[strings.Fields(key)[0]] {
			out = append(out, degradedFailure(key, known[key],
				found[key])...)
		}
	}
	return out
}

func degradedFailure(
	key string, known degradedKnown, found []degradedHit,
) []string {
	listed := map[string]bool{}
	for _, kind := range known.kinds {
		listed[kind] = true
	}
	now := map[string]bool{}
	var out []string
	for _, h := range found {
		if now[h.kind] {
			continue
		}
		now[h.kind] = true
		if !listed[h.kind] {
			out = append(out, fmt.Sprintf("%s: new %s violation: %s; "+
				"fix the engine, or list it in %s", key, h.kind,
				h.detail, degradedKnownPath))
		}
	}
	for _, kind := range known.kinds {
		if !now[kind] {
			out = append(out, fmt.Sprintf("%s no longer breaks "+
				"honesty (%s); remove it from %s", key, kind,
				degradedKnownPath))
		}
	}
	return out
}
