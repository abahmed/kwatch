package scenarios

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// Clusters fail in more than one way at once. The compound test takes two
// or three scenarios at random, starts them minutes apart in one cluster
// and the same namespaces, and in some of the rounds loses or delays what
// kwatch hears of one of them. Whatever happens next to a failure, kwatch
// must still find the cause it finds when that failure is alone, and must
// never explain one failure by an object of another.

const (
	// compoundEnv is how many rounds to run instead of compoundRounds.
	compoundEnv    = "KWATCH_COMPOUND"
	compoundRounds = 60
	// compoundSpread is how far apart the failures of a round begin.
	compoundSpread = 10 * time.Minute
	// compoundTail outlasts the wait of a cluster that is waking up: the
	// start of one failure's workload lengthens it for the others.
	compoundTail = 25 * time.Minute
	// compoundLate is how late the late observations of a round come.
	compoundLate = 45 * time.Second
	// compoundSeed makes every run judge the same rounds.
	compoundSeed = 20260929
)

// compoundLoss is what a round loses of its first failure.
type compoundLoss int

const (
	lossNone compoundLoss = iota
	// lossEvents loses every Kubernetes event.
	lossEvents
	// lossLate delivers the observations of one source late.
	lossLate
	compoundLosses
)

// compoundPart is one failure of a round.
type compoundPart struct {
	scenario scenario
	suffix   string
	log      replay.Log
}

func TestCompoundFailuresKeepTheirOwnCauses(t *testing.T) {
	rounds := compoundRounds
	if value := os.Getenv(compoundEnv); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil {
			t.Fatal(err)
		}
		rounds = n
	}
	pool := compoundPool()
	for i := range rounds {
		random := rand.New(rand.NewPCG(compoundSeed, uint64(i)))
		parts := compoundParts(pool, random)
		loss := compoundLoss(random.IntN(int(compoundLosses)))
		names := make([]string, len(parts))
		for j, part := range parts {
			names[j] = part.scenario.expect.Name
		}
		t.Run(fmt.Sprintf("%d/%s", i, strings.Join(names, "+")),
			func(t *testing.T) {
				t.Parallel()
				if process := sharedVictim(parts); process != "" {
					t.Skipf("%s is one program to kwatch, killed for "+
						"memory in two of them", process)
				}
				checkCompound(t, parts, loss)
			})
	}
}

// compoundPool is the scenarios that can share a cluster: those that fail
// a shared part of it (its DNS, its API server) explain the others.
func compoundPool() []scenario {
	all := stagingScenarios()
	var out []scenario
	for i, place := range stagingPlaces(all) {
		if len(place.shared) == 0 && all[i].expect.Root != "" &&
			!all[i].expect.Ambiguous {
			out = append(out, all[i])
		}
	}
	return out
}

func compoundParts(pool []scenario, random *rand.Rand) []compoundPart {
	n := 2 + random.IntN(2)
	var parts []compoundPart
	for i, at := range random.Perm(len(pool))[:n] {
		suffix := fmt.Sprintf("-cp%dx", i)
		start := stagingStart.Add(time.Duration(
			random.Int64N(int64(compoundSpread))))
		parts = append(parts, compoundPart{scenario: pool[at],
			suffix: suffix, log: pool[at].generate(start, suffix)})
	}
	return parts
}

func checkCompound(t *testing.T, parts []compoundPart, loss compoundLoss) {
	logs := make([]replay.Log, len(parts))
	for i, part := range parts {
		logs[i] = part.log
	}
	logs[0] = lose(logs[0], loss)
	together := replayLog(t, merge(stagingStart, logs...),
		replay.Options{Tail: compoundTail})
	crossed := crossBlames(together, parts)
	for _, line := range crossed {
		t.Errorf("loss %d: %s", loss, line)
	}
	if len(crossed) > 0 {
		t.Log("together:\n" + describeCauses(together))
	}
	told := toldRoots(together)
	for i, part := range parts {
		if i == 0 && loss != lossNone {
			continue // what is lost may leave its cause unknown
		}
		// Both end at the same moment: evidence ages out of either alike.
		single := merge(stagingStart, part.log)
		last := single.Entries[len(single.Entries)-1].At
		alone := replayLog(t, single,
			replay.Options{Tail: together.End.Sub(last)})
		if part.names(toldRoots(alone)) && !part.names(told) {
			t.Errorf("loss %d: %s names its root %s alone, together the "+
				"roots are %v", loss, part.scenario.expect.Name,
				part.scenario.expect.Root, told)
			t.Log("alone:\n" + describeCauses(alone) + "together:\n" +
				describeCauses(together))
		}
	}
}

// lose applies loss to log.
func lose(log replay.Log, loss compoundLoss) replay.Log {
	out := replay.Log{Start: log.Start}
	for _, entry := range log.Entries {
		o := entry.Observation
		switch {
		case loss == lossEvents && o.Kind == inventory.Noted:
			continue
		case loss == lossLate && o.Kind == inventory.Related:
			entry.At = entry.At.Add(compoundLate)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out
}

// describeCauses lists each incident told with its cause and score.
func describeCauses(result replay.Result) string {
	var out strings.Builder
	for _, p := range reportedIncidents(result) {
		fmt.Fprintf(&out, "  %s", p.Root)
		if p.Cause != nil {
			fmt.Fprintf(&out, " <- %s by %s, %.2f", p.Cause.Root,
				p.Cause.Rule, p.Cause.Score)
		}
		fmt.Fprintln(&out, ":", p.Note)
	}
	return out.String()
}

// names reports a root the label of the part accepts among roots.
func (p compoundPart) names(roots []string) bool {
	allowed := allowedRoots(p.scenario.expect)
	return slices.ContainsFunc(roots, func(root string) bool {
		return allowed[strings.ReplaceAll(root, p.suffix, "")] ||
			p.sameOutage(root)
	})
}

// sameOutage reports a root that is the same outage in the bigger
// cluster: nodes that are lost together are one outage, and are their
// zone's when another zone, of another part, is healthy.
func (p compoundPart) sameOutage(root string) bool {
	return strings.HasPrefix(p.scenario.expect.Root, "node//") &&
		(strings.HasPrefix(root, "node//") ||
			strings.HasPrefix(root, "zone//"))
}

// toldRoots are the roots and causes of the incidents people were told of,
// as they stand at the end and as each message said them.
func toldRoots(result replay.Result) []string {
	var out []string
	for _, p := range reportedIncidents(result) {
		out = append(out, p.Root)
		if p.Cause != nil {
			out = append(out, p.Cause.Root.String())
		}
	}
	for _, a := range announcements(result) {
		if a.cause() != nil {
			out = append(out, a.cause().Root.String())
		}
	}
	return out
}

// crossBlames are the incidents that explain an object of one part by an
// object of another. What has no part (a registry) may explain both.
func crossBlames(result replay.Result, parts []compoundPart) []string {
	partOf := func(id inventory.EntityID) string {
		for _, part := range parts {
			if strings.Contains(id.String(), part.suffix) {
				return part.suffix
			}
		}
		return ""
	}
	var out []string
	for _, p := range result.Incidents {
		for _, cause := range blamedOf(p) {
			from := partOf(cause)
			if from == "" || cause.Kind == kube.KindNode {
				// Nodes lost minutes apart are told as one outage.
				continue
			}
			for key := range p.Members {
				if to := partOf(key.Entity); to != "" && to != from {
					out = append(out, fmt.Sprintf("%s blamed for %s",
						cause, key.Entity))
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// blamedOf is the root of an incident and of its cause.
func blamedOf(p incident.Incident) []inventory.EntityID {
	out := []inventory.EntityID{p.Root}
	if p.Cause != nil {
		out = append(out, p.Cause.Root)
	}
	return out
}
