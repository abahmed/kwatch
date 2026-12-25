package scenarios

import (
	"fmt"
	"hash/fnv"
	"os"
	"strconv"
	"strings"
	"testing"
)

// shardEnv picks the scenarios the robustness suites replay, as "2/4":
// the second of four parts. CI runs every part, each on its own machine
// (`make scenarios-shard`). Unset replays them all.
const shardEnv = "KWATCH_SCENARIO_SHARD"

// shard is one part of the scenarios; the zero value holds them all.
type shard struct{ index, count uint64 }

func parseShard(text string) (shard, error) {
	if text == "" {
		return shard{}, nil
	}
	first, second, _ := strings.Cut(text, "/")
	index, err1 := strconv.ParseUint(first, 10, 32)
	count, err2 := strconv.ParseUint(second, 10, 32)
	if err1 != nil || err2 != nil || index < 1 || index > count {
		return shard{}, fmt.Errorf("%s=%q: want a part such as 2/4",
			shardEnv, text)
	}
	return shard{index: index, count: count}, nil
}

// holds deals the scenarios by a hash of their own, so that a part does
// not follow the sample the suites take by name.
func (s shard) holds(name string) bool {
	if s.count == 0 {
		return true
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte("shard/" + name))
	return h.Sum64()%s.count == s.index-1
}

func currentShard(t *testing.T) shard {
	t.Helper()
	s, err := parseShard(os.Getenv(shardEnv))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// shardOf keeps the scenarios of the part this run replays.
func shardOf(t *testing.T, all []restoreScenario) []restoreScenario {
	t.Helper()
	part := currentShard(t)
	var out []restoreScenario
	for _, s := range all {
		if part.holds(s.name) {
			out = append(out, s)
		}
	}
	return out
}

func TestShardsHoldEveryScenarioOnce(t *testing.T) {
	const parts = 4
	var sizes [parts]int
	all := library()
	for _, s := range all {
		in := 0
		for i := range parts {
			part := shard{index: uint64(i) + 1, count: parts}
			if part.holds(s.expect.Name) {
				in++
				sizes[i]++
			}
		}
		if in != 1 {
			t.Errorf("%s is in %d parts", s.expect.Name, in)
		}
	}
	for i, size := range sizes {
		if size < len(all)/parts/2 {
			t.Errorf("part %d holds only %d scenarios", i+1, size)
		}
	}
}

func TestShardTextMustNameAPart(t *testing.T) {
	if s, err := parseShard("2/4"); err != nil ||
		s != (shard{index: 2, count: 4}) {
		t.Errorf("2/4 is %+v, %v", s, err)
	}
	for _, bad := range []string{"0/4", "5/4", "2", "a/b", "1/4x", "1/0"} {
		if _, err := parseShard(bad); err == nil {
			t.Errorf("%q is taken as a part", bad)
		}
	}
}
