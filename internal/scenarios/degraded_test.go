package scenarios

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// degradedModeEnv picks how much of the library the degraded-input
// checks replay: unset takes one scenario in degradedSampleDefault by a
// stable hash of its name, a number N one in N, "full" every one.
const degradedModeEnv = "KWATCH_DEGRADED"

const degradedSampleDefault = 8

// TestDegradedInputsStayHonest replays scenarios under the data loss
// real clusters show (see degraded_transform_test.go) and checks the
// honesty invariant: kwatch may hedge, say "not found yet", state a
// lower confidence or answer later, but it must never tell a cause the
// scenario's label does not allow, and must never page for a scenario
// whose expected tier is lower.
//
// A violation is a real defect of the engine, not of the test. The
// known list (testdata/degraded_known.txt) holds the ones open today:
// a new violation fails, and so does a listed one that no longer
// happens, so the list only shrinks. After a deliberate change, rewrite
// it for the sample and review the diff:
//
//	KWATCH_DEGRADED=full go test ./internal/scenarios \
//	  -run TestDegradedInputsStayHonest -update-degraded
func TestDegradedInputsStayHonest(t *testing.T) {
	runParallelUnlessUpdating(t)
	every, err := degradedSample(os.Getenv(degradedModeEnv))
	if err != nil {
		t.Fatal(err)
	}
	all := restoreScenarios(t)
	var sampled []restoreScenario
	for _, s := range all {
		if restoreSampled(s.name, every) {
			sampled = append(sampled, s)
		}
	}
	sampled = shardOf(t, sampled)
	found := checkDegraded(t, sampled)
	if *updateDegraded {
		writeDegradedKnown(t, found, sampled)
		return
	}
	known, err := readDegradedKnown()
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range degradedFailures(known, found, sampled,
		all) {
		t.Error(failure)
	}
}

// degradedSample reads KWATCH_DEGRADED: one scenario in how many.
func degradedSample(value string) (uint32, error) {
	switch value {
	case "":
		return degradedSampleDefault, nil
	case "full":
		return 1, nil
	}
	n, err := strconv.ParseUint(value, 10, 32)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%s=%q: want full or a positive number",
			degradedModeEnv, value)
	}
	return uint32(n), nil
}

// degradedHit is one violation of the invariant.
type degradedHit struct {
	// kind is "wrong-cause" or "over-page".
	kind   string
	family string
	detail string
}

// checkDegraded replays every degradation of every scenario in
// parallel and returns the hits by "scenario family".
func checkDegraded(
	t *testing.T, scenarios []restoreScenario,
) map[string][]degradedHit {
	var mu sync.Mutex
	found := map[string][]degradedHit{}
	t.Run("degrade", func(t *testing.T) {
		for _, s := range scenarios {
			t.Run(s.name, func(t *testing.T) {
				t.Parallel()
				hits := degradeScenario(t, s)
				mu.Lock()
				defer mu.Unlock()
				for _, h := range hits {
					key := s.name + " " + h.family
					found[key] = append(found[key], h)
				}
			})
		}
	})
	return found
}

// degradeScenario replays every degradation of one scenario and judges
// each against the undegraded replay.
func degradeScenario(t *testing.T, s restoreScenario) []degradedHit {
	log, e, base := replayScenario(t, s.dir, s.name)
	owners := ownershipOf(log)
	var hits []degradedHit
	for _, d := range degradationsOf(log, e, base) {
		got, err := runDegraded(d)
		if err != nil {
			t.Errorf("%s %s (%s): %v", s.name, d.family, d.label, err)
			continue
		}
		for _, h := range honestyHits(e, owners, base, got,
			d.family) {
			h.family = d.family
			h.detail = d.label + ": " + h.detail
			hits = append(hits, h)
		}
	}
	return hits
}

// runDegraded replays a degradation through a fresh engine.
func runDegraded(d degradation) (replay.Result, error) {
	deps := withSync(newDependenciesStale(d.opts.Stale, d.hidden...), d.opts)
	return replay.Run(context.Background(), d.log, deps, d.opts)
}

// honestyHits judges a degraded replay. What the undegraded replay
// already did is not judged again: the gates own that.
func honestyHits(
	e expectation, owners ownership, base, got replay.Result,
	family string,
) []degradedHit {
	var hits []degradedHit
	baseWrong := degradedWrongRoots(e, owners, announcements(base), "")
	wrong := degradedWrongRoots(e, owners, announcements(got), family)
	baseBlamed := blamed(e, base)
	wrong = minus(append(wrong, blamed(e, hedgeFiltered(got, family))...),
		append(baseWrong, baseBlamed...))
	if len(wrong) > 0 {
		hits = append(hits, degradedHit{kind: "wrong-cause",
			detail: fmt.Sprintf("told %s, label allows %s",
				strings.Join(wrong, ", "), allowedText(e))})
	}
	if pages, limit := pagesRaised(got), pageAllowance(e,
		pagesRaised(base)); pages > limit {
		hits = append(hits, degradedHit{kind: "over-page",
			detail: fmt.Sprintf("%d pages, label tier %q allows %d",
				pages, e.Tier, limit)})
	}
	return hits
}

// allowedText names what the label allows as the cause.
func allowedText(e expectation) string {
	roots := e.roots()
	if len(roots) == 0 {
		return "no cause (quiet)"
	}
	return strings.Join(roots, ", ")
}

// pageAllowance is how many pages a degraded replay may raise: the
// label's, when its tier is a page, otherwise none. A replay that
// already paged more without degradation is not held to less.
func pageAllowance(e expectation, basePages int) int {
	limit := 0
	if !e.Quiet && e.Tier == incident.Page.String() {
		limit = pageLimit(e)
	}
	return max(limit, basePages)
}

// minus lists the entries of a that b does not have, once each.
func minus(a, b []string) []string {
	have := map[string]bool{}
	for _, s := range b {
		have[s] = true
	}
	var out []string
	for _, s := range a {
		if !have[s] {
			have[s] = true
			out = append(out, s)
		}
	}
	return out
}
