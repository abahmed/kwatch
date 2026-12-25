package scenarios

import (
	"flag"
	"fmt"
	"hash/fnv"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// TestScenarioRestoreParity restarts kwatch in the middle of committed
// scenarios and compares the result with the uninterrupted replay. The
// restored run must end with the same open incidents (root, members,
// tier, state), the same stated cause and confidence level, and tell
// people the same after the restart; see restore_parity_session_test.go
// for how the restart is made and restartAllowed for what may differ.
//
// Each sampled scenario restarts twice, in separate runs: in the middle
// of its log, and just after its first message. KWATCH_RESTORE_SAMPLE
// picks the sample: unset takes one scenario in restoreSampleDefault by
// a stable hash of its name, a number N one in N, "all" every one.
//
// testdata/restore_parity_known.txt lists the scenarios known to diverge
// today and how. A listed scenario may diverge in the kinds its line
// names; any other divergence fails, and so does a listed one that no
// longer diverges, so the list only shrinks. Every listed scenario is
// restarted on every run, whatever the sample, so a fix that makes one
// pass fails the run until its line is removed. After a deliberate change,
// rewrite it for the sample and review the diff:
//
//	KWATCH_RESTORE_SAMPLE=all go test ./internal/scenarios \
//	  -run TestScenarioRestoreParity -update-restore-parity
func TestScenarioRestoreParity(t *testing.T) {
	runParallelUnlessUpdating(t)
	every, err := restoreSample(os.Getenv("KWATCH_RESTORE_SAMPLE"))
	if err != nil {
		t.Fatal(err)
	}
	all := restoreScenarios(t)
	known, knownErr := readRestoreKnown()
	if knownErr != nil && !*updateRestoreParity {
		t.Fatal(knownErr)
	}
	var sampled []restoreScenario
	for _, s := range all {
		_, listed := known[s.name]
		if listed || restoreSampled(s.name, every) {
			sampled = append(sampled, s)
		}
	}
	sampled = shardOf(t, sampled)
	found := checkRestores(t, sampled)
	if *updateRestoreParity {
		writeRestoreKnown(t, found, sampled)
		return
	}
	for _, failure := range restoreFailures(known, found, sampled, all) {
		t.Error(failure)
	}
}

var updateRestoreParity = flag.Bool("update-restore-parity", false,
	"rewrite testdata/restore_parity_known.txt with the divergences found")

// restoreSampleDefault: one scenario in eight is restarted by default.
const restoreSampleDefault = 8

// restoreSample reads KWATCH_RESTORE_SAMPLE: one scenario in how many.
func restoreSample(value string) (uint32, error) {
	switch value {
	case "":
		return restoreSampleDefault, nil
	case "all":
		return 1, nil
	}
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("KWATCH_RESTORE_SAMPLE=%q: want all or a "+
			"positive number", value)
	}
	return uint32(n), nil
}

// restoreSampled picks one name in every by a stable hash, so the same
// scenarios are restarted on every run and every machine.
func restoreSampled(name string, every uint32) bool {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return h.Sum32()%every == 0
}

// restoreScenario is one committed scenario and where it lives.
type restoreScenario struct {
	dir, name string
}

// restoreScenarios are every committed scenario: labelled, held out and
// recorded.
func restoreScenarios(t *testing.T) []restoreScenario {
	t.Helper()
	var out []restoreScenario
	for _, s := range library() {
		out = append(out, restoreScenario{labelledDir, s.expect.Name})
	}
	for _, s := range heldoutLibrary() {
		out = append(out, restoreScenario{heldoutDir, s.expect.Name})
	}
	for _, name := range recordedNames(t) {
		out = append(out, restoreScenario{recordedDir, name})
	}
	return out
}

// checkRestores restarts every scenario in parallel and returns the
// divergences of each one that has any.
func checkRestores(
	t *testing.T, scenarios []restoreScenario,
) map[string][]divergence {
	var mu sync.Mutex
	found := map[string][]divergence{}
	t.Run("restarts", func(t *testing.T) {
		for _, s := range scenarios {
			t.Run(s.name, func(t *testing.T) {
				t.Parallel()
				diverged := checkRestore(t, s)
				for _, d := range diverged {
					t.Logf("%s: %s", d.kind, d.detail)
				}
				if len(diverged) > 0 {
					mu.Lock()
					found[s.name] = diverged
					mu.Unlock()
				}
			})
		}
	})
	return found
}

// checkRestore restarts one scenario at each of its cuts.
func checkRestore(t *testing.T, s restoreScenario) []divergence {
	log, e, full := replayScenario(t, s.dir, s.name)
	var out []divergence
	for _, cut := range restoreCuts(log, e, full) {
		run := runRestored(t, log, e, cut, full)
		for _, d := range compareRestored(full, run, cut) {
			d.detail = cut.name + ": " + d.detail
			out = append(out, d)
		}
	}
	return out
}

// compareRestored lists how a restored run differs from full.
func compareRestored(
	full replay.Result, run restoredRun, cut restoreCut,
) []divergence {
	out := compareOpen(openIncidents(full), openIncidents(run.second))
	return append(out, compareTold(toldMessages(full),
		toldMessages(run.first, run.second), toldBy(full, cut.at))...)
}

// restoreCuts are the restarts of one scenario: in the middle of its
// log, and just after its first message. A cut before the initial sync
// of a cold start is left out (that is a second cold start, not a
// restore), and so is one with nothing before it.
func restoreCuts(
	log replay.Log, e expectation, full replay.Result,
) []restoreCut {
	var cuts []restoreCut
	if n := len(log.Entries); n > 1 {
		at := log.Entries[n/2].At.Add(-time.Nanosecond)
		cuts = append(cuts, cutAt(log, "middle", at))
	}
	if len(full.Times) > 0 {
		at := full.Times[0].Add(time.Nanosecond)
		cuts = append(cuts, cutAt(log, "after first message", at))
	}
	syncAt := e.options(log.Start).SyncAt
	var out []restoreCut
	for _, cut := range cuts {
		last := log.Start
		if cut.index > 0 {
			last = log.Entries[cut.index-1].At
		}
		if cut.at.After(last) && !cut.at.Before(syncAt) {
			out = append(out, cut)
		}
	}
	return out
}

// cutAt is the restart at at: the second session gets every entry after.
func cutAt(log replay.Log, name string, at time.Time) restoreCut {
	index := sort.Search(len(log.Entries), func(i int) bool {
		return log.Entries[i].At.After(at)
	})
	return restoreCut{name: name, at: at, index: index}
}

// kindsOf lists the kinds of divergences, sorted and once each.
func kindsOf(list []divergence) []string {
	set := map[string]bool{}
	for _, d := range list {
		set[d.kind] = true
	}
	return sortedSet(set)
}

func joinKinds(list []divergence) string {
	return strings.Join(kindsOf(list), ",")
}
