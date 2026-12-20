package scenarios

import (
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// The known-violations list is a ratchet over the message invariants.
// Every line is "scenario rule": a violation seen today that is a bug
// candidate, not yet fixed. A violation that is not listed fails the
// test (new bug); a listed one that no longer happens fails it too
// (fixed: delete the line). Regenerate on purpose with:
//
//	go test ./internal/scenarios -run TestMessageInvariants \
//	    -update-invariants
var updateInvariants = flag.Bool("update-invariants", false,
	"rewrite testdata/message-invariants-known.txt")

var knownInvariantsPath = filepath.Join("testdata",
	"message-invariants-known.txt")

const knownInvariantsHeader = "# Message-invariant violations known " +
	"today, one \"scenario rule\" per line.\n" +
	"# See invariants_scenarios_test.go: the list only shrinks.\n"

// scenarioViolations replays one scenario and checks every message.
func scenarioViolations(t *testing.T, name string) map[string]string {
	t.Helper()
	_, _, result := replayScenario(t, labelledDir, name)
	found := map[string]string{}
	for i, msg := range result.Messages {
		m := invMsg{Msg: msg}
		if i < len(result.Decisions) {
			m.Dec = result.Decisions[i]
		}
		for _, v := range checkInvariants(m) {
			found[name+" "+v.Rule] = v.Detail + "\n    message: " + msg.Note
		}
	}
	return found
}

func readKnownInvariants(t *testing.T) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(knownInvariantsPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" &&
			!strings.HasPrefix(line, "#") {
			known[line] = true
		}
	}
	return known
}

func writeKnownInvariants(t *testing.T, found map[string]string) {
	t.Helper()
	keys := sortedInvKeys(found)
	writeGolden(t, knownInvariantsPath,
		knownInvariantsHeader+strings.Join(keys, "\n")+"\n")
}

func sortedInvKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestMessageInvariants checks every message of every scenario against
// the invariants and holds the result to the known-violations list.
func TestMessageInvariants(t *testing.T) {
	var mu sync.Mutex
	found := map[string]string{}
	t.Run("scenarios", func(t *testing.T) {
		for _, s := range library() {
			name := s.expect.Name
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				got := scenarioViolations(t, name)
				mu.Lock()
				defer mu.Unlock()
				for k, v := range got {
					found[k] = v
				}
			})
		}
	})
	if *updateInvariants {
		for _, k := range sortedInvKeys(found) {
			t.Logf("%s\n    %s", k, found[k])
		}
		writeKnownInvariants(t, found)
		return
	}
	known := readKnownInvariants(t)
	for _, k := range sortedInvKeys(found) {
		if !known[k] {
			t.Errorf("new violation %s\n    %s", k, found[k])
		}
	}
	for k := range known {
		if _, ok := found[k]; !ok {
			t.Errorf("known violation no longer happens, remove: %s", k)
		}
	}
}
