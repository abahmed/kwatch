package scenarios

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// incrementalCheckEnv set to 1 runs TestIncrementalSolveMatchesFullSolve.
// It solves every snapshot of the library twice, about 25 minutes under
// -race, so only the weights shard of scripts/scenarios-shard.sh, which
// runs without it, sets it.
const incrementalCheckEnv = "KWATCH_INCREMENTAL_CHECK"

// TestIncrementalSolveMatchesFullSolve replays every scenario through
// the engine and, after each Solve, solves the same snapshot again from
// an empty cache. The cached areas must state what the full solve
// states: the same causes with the same row, mode, level and
// confidence, the same held causes and the same unexplained failures.
// A cached area that keeps a stale verdict misses an input: something a
// row, a mode or a scorer read that the area does not list.
func TestIncrementalSolveMatchesFullSolve(t *testing.T) {
	if os.Getenv(incrementalCheckEnv) != "1" {
		t.Skip("set " + incrementalCheckEnv + "=1 to compare every " +
			"cached solve with a full one")
	}
	t.Parallel()
	part := currentShard(t)
	for _, s := range library() {
		if !part.holds(s.expect.Name) {
			continue
		}
		t.Run(s.expect.Name, func(t *testing.T) {
			t.Parallel()
			log := s.generate(scenarioStart, "")
			opts := s.expect.options(log.Start)
			check := &fullSolveCheck{solver: explain.NewSolver()}
			deps := composeWithExplainer(kindSet(s.expect.hiddenKinds()),
				nil, check)
			if _, err := replay.Run(context.Background(), log,
				withSync(deps, opts), opts); err != nil {
				t.Fatal(err)
			}
			if check.first != "" {
				t.Errorf("%d solves differ from a full solve; the first:\n%s",
					check.differ, check.first)
			}
		})
	}
}

// fullSolveCheck is an explainer that compares, after each Solve, the
// solver's cached areas with a full solve of the same snapshot.
type fullSolveCheck struct {
	solver *explain.Solver
	mu     sync.Mutex
	solves int
	differ int
	first  string
}

func (c *fullSolveCheck) Solve(
	s explain.Snapshot, dirty []inventory.EntityID,
) []explain.Area {
	areas := c.solver.Solve(s, dirty)
	full := explain.NewSolver()
	full.Solve(s, nil)
	cached, want := verdictLines(c.solver.Areas()),
		verdictLines(full.Areas())
	c.mu.Lock()
	defer c.mu.Unlock()
	c.solves++
	if cached != want {
		c.differ++
		if c.first == "" {
			c.first = fmt.Sprintf("solve %d at %s\n--- cached:\n%s\n"+
				"--- full:\n%s", c.solves, s.Now.Format(time.RFC3339),
				cached, want)
		}
	}
	return areas
}

// Due passes the solver's timer through, as production does.
func (c *fullSolveCheck) Due(now time.Time) bool { return c.solver.Due(now) }

// verdictLines renders what areas state, one sorted line per cause,
// held cause and unexplained failure.
func verdictLines(areas []explain.Area) string {
	var lines []string
	for _, area := range areas {
		for _, c := range area.Causes {
			ids := make([]string, 0, len(c.Covers))
			for _, id := range c.Covers {
				ids = append(ids, id.String())
			}
			lines = append(lines, fmt.Sprintf(
				"cause %s row=%s mode=%s level=%v confidence=%.3f covers %s",
				c.Root, c.Row, c.Mode, c.Level, c.Confidence,
				strings.Join(ids, ",")))
		}
		for _, h := range area.Held {
			lines = append(lines, "held "+h.Root.String())
		}
		for _, id := range area.Unexplained {
			lines = append(lines, "unexplained "+id.String())
		}
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}
