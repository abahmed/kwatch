package scenarios

import (
	"context"
	"flag"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/abahmed/kwatch/internal/replay"
)

// TestMetamorphic runs every committed scenario through relations that
// must not change what kwatch concludes, and compares the structured
// verdict (incidents with root, state, tier, cause rule and confidence,
// members; decisions with action, root, tier, reason and time from the
// start), never the wording:
//
//   - permute: observations sharing a timestamp arrive in another order;
//   - rename: namespaces and the objects in them get other names (the
//     verdict is mapped back);
//   - shift: every time moves by a constant, across midnight and
//     daylight saving changes;
//   - duplicate: observations are delivered twice in a row;
//   - resync: observed objects are delivered again a few seconds later;
//   - noise: a healthy workload appears in another namespace.
//
// KWATCH_META_SEED picks the seed (default 1; the one in use is
// logged), KWATCH_META_SAMPLE the scenarios: unset one in eight by a
// stable hash of the name, a number N one in N, "all" every one, and
// KWATCH_META_RELATIONS a comma list of relations to run, and
// KWATCH_META_ONLY a comma list of scenarios to run instead of the
// sample. The same seed transforms the same scenario the same way on
// every machine.
//
// testdata/metamorphic_known.txt lists the pairs known to violate a
// relation today (engine bugs found by the harness). Any other
// violation fails, and so does a listed pair that holds now, so the
// list only shrinks. The listed pairs belong to seed 1; under another
// seed only unlisted violations fail. After a deliberate change:
//
//	KWATCH_META_SAMPLE=all go test ./internal/scenarios \
//	  -run TestMetamorphic -update-metamorphic
func TestMetamorphic(t *testing.T) {
	t.Parallel()
	cfg := readMetaConfig(t)
	t.Logf("metamorphic: seed=%d sample=%s relations=%s", cfg.seed,
		cfg.sampleText, strings.Join(cfg.relationNames(), ","))
	var chosen []restoreScenario
	for _, s := range restoreScenarios(t) {
		if cfg.sampled(s.name) {
			chosen = append(chosen, s)
		}
	}
	chosen = shardOf(t, chosen)
	found, applied := runMetamorphic(t, cfg, chosen)
	t.Logf("metamorphic: %d scenarios; relation applied to: %v",
		len(chosen), applied)
	covered := func(k metaKey) bool {
		return cfg.has(k.relation) && cfg.inSample(chosen, k.scenario)
	}
	if *updateMetamorphic {
		writeMetaKnown(t, found, covered)
		return
	}
	known, err := readMetaKnown()
	if err != nil {
		t.Fatal(err)
	}
	for _, failure := range metaFailures(known, found, covered,
		cfg.seed == metaDefaultSeed) {
		t.Error(failure)
	}
}

var updateMetamorphic = flag.Bool("update-metamorphic", false,
	"rewrite testdata/metamorphic_known.txt with the violations found")

const (
	metaDefaultSeed   = 1
	metaSampleDefault = 8
)

// metaConfig is what the environment selects.
type metaConfig struct {
	seed       uint64
	every      uint32
	sampleText string
	relations  []metaRelation
	// only, when set, is the list of scenarios to run, whatever the
	// sample is.
	only map[string]bool
}

func readMetaConfig(t *testing.T) metaConfig {
	t.Helper()
	cfg := metaConfig{seed: metaDefaultSeed, every: metaSampleDefault,
		sampleText: "1/8"}
	if v := os.Getenv("KWATCH_META_SEED"); v != "" {
		seed, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("KWATCH_META_SEED=%q: %v", v, err)
		}
		cfg.seed = seed
	}
	switch v := os.Getenv("KWATCH_META_SAMPLE"); v {
	case "":
	case "all":
		cfg.every, cfg.sampleText = 1, "all"
	default:
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil || n == 0 {
			t.Fatalf("KWATCH_META_SAMPLE=%q: want all or a positive "+
				"number", v)
		}
		cfg.every, cfg.sampleText = uint32(n), "1/"+v
	}
	if v := os.Getenv("KWATCH_META_ONLY"); v != "" {
		cfg.only = map[string]bool{}
		for _, name := range strings.Split(v, ",") {
			cfg.only[strings.TrimSpace(name)] = true
		}
		cfg.sampleText = "only " + v
	}
	cfg.relations = metaRelations()
	if v := os.Getenv("KWATCH_META_RELATIONS"); v != "" {
		cfg.relations = selectRelations(t, cfg.relations, v)
	}
	return cfg
}

func selectRelations(
	t *testing.T, all []metaRelation, list string,
) []metaRelation {
	t.Helper()
	var out []metaRelation
	for _, name := range strings.Split(list, ",") {
		found := false
		for _, r := range all {
			if r.name == strings.TrimSpace(name) {
				out, found = append(out, r), true
			}
		}
		if !found {
			t.Fatalf("KWATCH_META_RELATIONS: no relation %q", name)
		}
	}
	return out
}

func (c metaConfig) relationNames() []string {
	var out []string
	for _, r := range c.relations {
		out = append(out, r.name)
	}
	return out
}

func (c metaConfig) has(relation string) bool {
	for _, r := range c.relations {
		if r.name == relation {
			return true
		}
	}
	return false
}

func (c metaConfig) sampled(name string) bool {
	if c.only != nil {
		return c.only[name]
	}
	return restoreSampled("metamorphic/"+name, c.every)
}

func (c metaConfig) inSample(
	chosen []restoreScenario, name string,
) bool {
	for _, s := range chosen {
		if s.name == name {
			return true
		}
	}
	return false
}

// rng is the random source of one scenario under one relation: the
// seed, the scenario and the relation decide it, nothing else.
func (c metaConfig) rng(scenario, relation string) *rand.Rand {
	h := fnv.New64a()
	_, _ = h.Write([]byte(scenario + "\x00" + relation))
	return rand.New(rand.NewPCG(c.seed, h.Sum64()))
}

// runMetamorphic runs the chosen scenarios in parallel and returns the
// first difference of each pair that violates its relation.
func runMetamorphic(
	t *testing.T, cfg metaConfig, chosen []restoreScenario,
) (map[metaKey]string, map[string]int) {
	var mu sync.Mutex
	found := map[metaKey]string{}
	applied := map[string]int{}
	t.Run("scenarios", func(t *testing.T) {
		for _, s := range chosen {
			t.Run(s.name, func(t *testing.T) {
				t.Parallel()
				diffs, ran := checkMetamorphic(t, cfg, s)
				mu.Lock()
				defer mu.Unlock()
				for _, name := range ran {
					applied[name]++
				}
				for key, diff := range diffs {
					t.Logf("%s:\n%s", key, diff)
					found[key] = firstLine(diff)
				}
			})
		}
	})
	return found, applied
}

func firstLine(diff string) string {
	line := strings.Fields(strings.SplitN(diff, "\n", 2)[0])
	text := strings.Join(line, " ")
	if len(text) > knownReasonMax {
		text = text[:knownReasonMax] + "..."
	}
	return text
}

// checkMetamorphic runs one scenario through every relation and returns
// the differences, with their full text, by pair, and the relations
// that had something to change in it.
func checkMetamorphic(
	t *testing.T, cfg metaConfig, s restoreScenario,
) (map[metaKey]string, []string) {
	log, e, full := replayScenario(t, s.dir, s.name)
	base := metaVerdict(full, log.Start, metaIdentity)
	out := map[metaKey]string{}
	var ran []string
	for _, rel := range cfg.relations {
		v, ok, err := rel.apply(cfg.rng(s.name, rel.name), log)
		if err != nil {
			t.Fatalf("%s %s: %v", s.name, rel.name, err)
		}
		if !ok {
			continue
		}
		ran = append(ran, rel.name)
		got := metaRun(t, v, e)
		if !metaEqual(base, got) {
			out[metaKey{s.name, rel.name}] = metaDiff(base, got, 8)
		}
	}
	return out, ran
}

// metaRun replays a variant as the scenario's own run is replayed.
func metaRun(t *testing.T, v metaVariant, e expectation) []string {
	t.Helper()
	opts := e.options(v.log.Start)
	result, err := replay.Run(context.Background(), v.log,
		withSync(newDependencies(e.hiddenKinds()...), opts), opts)
	if err != nil {
		t.Fatal(fmt.Errorf("%s: %w", e.Name, err))
	}
	return metaVerdict(result, v.log.Start, v.back)
}
