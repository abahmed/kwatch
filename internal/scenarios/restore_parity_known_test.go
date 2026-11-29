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

// restoreKnownPath lists the scenarios known to diverge after a restart.
var restoreKnownPath = filepath.Join("testdata", "restore_parity_known.txt")

const restoreKnownHeader = "# Scenarios whose restored run diverges " +
	"from the uninterrupted one.\n" +
	"# A line is \"name kinds reason\": the kinds it may diverge in " +
	"and the\n" +
	"# first difference found. See restore_parity_test.go; the list " +
	"only shrinks.\n"

// restoreKnown is one line of the list.
type restoreKnown struct {
	kinds  []string
	reason string
}

// readRestoreKnown loads the committed list. A missing file is an error,
// as a list that is silently absent holds nothing.
func readRestoreKnown() (map[string]restoreKnown, error) {
	data, err := os.ReadFile(restoreKnownPath)
	if err != nil {
		return nil, fmt.Errorf("%w; create it with: go test "+
			"./internal/scenarios -run TestScenarioRestoreParity "+
			"-update-restore-parity", err)
	}
	out := map[string]restoreKnown{}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.SplitN(line, " ", 3)
		if len(fields) < 3 {
			return nil, fmt.Errorf("%s line %d: want \"name kinds "+
				"reason\", got %q", restoreKnownPath, n, line)
		}
		out[fields[0]] = restoreKnown{
			kinds: strings.Split(fields[1], ","), reason: fields[2],
		}
	}
	return out, scanner.Err()
}

// writeRestoreKnown rewrites the list with the divergences found in
// the sample. A line keeps its reason, which a person may have edited;
// the lines of scenarios outside the sample are kept as they are.
func writeRestoreKnown(
	t *testing.T, found map[string][]divergence,
	sampled []restoreScenario,
) {
	t.Helper()
	known, err := readRestoreKnown()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	inSample := map[string]bool{}
	for _, s := range sampled {
		inSample[s.name] = true
	}
	var lines []string
	for name, k := range known {
		if !inSample[name] {
			lines = append(lines, name+" "+strings.Join(k.kinds, ",")+
				" "+k.reason)
		}
	}
	for name, list := range found {
		reason := knownReason(list)
		if k, ok := known[name]; ok {
			reason = k.reason
		}
		lines = append(lines, name+" "+joinKinds(list)+" "+reason)
	}
	sort.Strings(lines)
	text := restoreKnownHeader + strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(restoreKnownPath, []byte(text),
		0o600); err != nil {
		t.Fatal(err)
	}
}

// knownReason is the first difference, on one short line.
func knownReason(list []divergence) string {
	reason := strings.Join(strings.Fields(list[0].detail), " ")
	if len(reason) > knownReasonMax {
		reason = reason[:knownReasonMax] + "..."
	}
	return reason
}

// knownReasonMax bounds a generated reason; people shorten it further.
const knownReasonMax = 100

// restoreFailures lists what breaks the list's rules: a scenario that
// diverges without its line, or in a kind its line does not name; a
// listed one that no longer diverges in a kind its line names; a listed
// name that is not a scenario. Listed scenarios outside the sample are
// not checked.
func restoreFailures(
	known map[string]restoreKnown, found map[string][]divergence,
	sampled, all []restoreScenario,
) []string {
	var out []string
	exists := map[string]bool{}
	for _, s := range all {
		exists[s.name] = true
	}
	for _, name := range sortedKnown(known) {
		if !exists[name] {
			out = append(out, name+" is not a scenario; remove it from "+
				restoreKnownPath)
		}
	}
	for _, s := range sampled {
		out = append(out,
			restoreFailure(s.name, known[s.name], found[s.name])...)
	}
	return out
}

func restoreFailure(
	name string, known restoreKnown, found []divergence,
) []string {
	if len(found) == 0 && len(known.kinds) > 0 {
		return []string{name + " restores in parity now; remove it " +
			"from " + restoreKnownPath}
	}
	listed := map[string]bool{}
	for _, kind := range known.kinds {
		listed[kind] = true
	}
	now := map[string]bool{}
	var out []string
	for _, d := range found {
		now[d.kind] = true
		if !listed[d.kind] {
			out = append(out, fmt.Sprintf("%s diverges after a restart "+
				"(%s): %s; fix it, or list it in %s", name, d.kind,
				d.detail, restoreKnownPath))
		}
	}
	for _, kind := range known.kinds {
		if !now[kind] {
			out = append(out, fmt.Sprintf("%s no longer diverges in %s "+
				"after a restart; remove it from its line in %s", name,
				kind, restoreKnownPath))
		}
	}
	return out
}

func sortedKnown(known map[string]restoreKnown) []string {
	out := make([]string, 0, len(known))
	for name := range known {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
