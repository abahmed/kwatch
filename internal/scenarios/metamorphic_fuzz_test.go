package scenarios

import (
	"context"
	"runtime"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/replay"
)

// fuzzScenarios supply the observations a fuzz input chooses from.
var fuzzScenarios = []string{
	"bad-rollout", "ack-annotation", "etcd-down", "pvc-full",
	"node-cni-not-ready", "kubelet-cert-expired",
	"dns-storm-from-looping-workload",
}

const (
	// fuzzRecord is the size of one record of an input.
	fuzzRecord = 4
	// fuzzMaxEntries caps a stream, so one input stays fast.
	fuzzMaxEntries = 120
	// fuzzMaxAlloc bounds what one replay may allocate.
	fuzzMaxAlloc = 512 << 20
	// fuzzStep is the unit of the time between two entries.
	fuzzStep = 5 * time.Second
)

// FuzzReplayStream replays a stream of observations decoded from the
// input and checks that kwatch does not panic or fail, tracks a bounded
// number of incidents and decisions, allocates a bounded amount, and
// decides the same on a second run of the same stream. Each record of
// the input (four bytes) picks an observation from the committed
// scenarios (two bytes), the time since the previous one (one byte,
// in steps of five seconds) and flags: the low two bits move its
// namespace to a variant, bit 2 delivers it twice.
func FuzzReplayStream(f *testing.F) {
	pool := fuzzPool(f)
	for _, seed := range fuzzSeeds(len(pool)) {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		log := decodeStream(pool, data)
		first, allocated := fuzzReplay(t, log)
		if allocated > fuzzMaxAlloc {
			t.Fatalf("replay allocated %d bytes for %d entries", allocated,
				len(log.Entries))
		}
		n := len(log.Entries)
		if got := len(first.Incidents); got > 4*n+16 {
			t.Fatalf("%d incidents for %d entries", got, n)
		}
		if got := len(first.Decisions); got > 8*n+64 {
			t.Fatalf("%d decisions for %d entries", got, n)
		}
		second, _ := fuzzReplay(t, log)
		want := metaVerdict(first, log.Start, metaIdentity)
		got := metaVerdict(second, log.Start, metaIdentity)
		if !metaEqual(want, got) {
			t.Fatalf("two runs of one stream decide differently:\n%s",
				metaDiff(want, got, 8))
		}
	})
}

// fuzzPool is every entry of the fuzz scenarios, with its time counted
// from the start of its log.
func fuzzPool(tb testing.TB) []replay.Entry {
	tb.Helper()
	var pool []replay.Entry
	for _, name := range fuzzScenarios {
		log, _, err := readScenarioFrom(labelledDir, name)
		if err != nil {
			tb.Fatal(err)
		}
		pool = append(pool, log.Entries...)
	}
	return pool
}

// fuzzSeeds are inputs that replay the start of each scenario in order.
func fuzzSeeds(poolSize int) [][]byte {
	var out [][]byte
	offset := 0
	for _, name := range fuzzScenarios {
		log, _, err := readScenarioFrom(labelledDir, name)
		if err != nil {
			continue
		}
		var seed []byte
		for i := 0; i < len(log.Entries) && i < 60; i++ {
			at := offset + i
			seed = append(seed, byte(at>>8), byte(at), 1, 0)
		}
		offset += len(log.Entries)
		out = append(out, seed)
	}
	return append(out, []byte{}, make([]byte, 8*fuzzRecord))
}

// fuzzStart is where every decoded stream starts, as the scenarios do.
var fuzzStart = time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)

// decodeStream turns input bytes into a log: entries never go back in
// time, and the namespace variant never touches a cluster-scoped entity.
func decodeStream(pool []replay.Entry, data []byte) replay.Log {
	log := replay.Log{Start: fuzzStart}
	at := fuzzStart
	for i := 0; i+fuzzRecord <= len(data) && len(log.Entries) < fuzzMaxEntries &&
		len(pool) > 0; i += fuzzRecord {
		rec := data[i : i+fuzzRecord]
		at = at.Add(time.Duration(rec[2]) * fuzzStep)
		entry := pool[(int(rec[0])<<8|int(rec[1]))%len(pool)]
		entry.At, entry.Observation.At = at, at
		entry.Observation = fuzzVariant(entry.Observation, rec[3]&3)
		log.Entries = append(log.Entries, entry)
		if rec[3]&4 != 0 {
			log.Entries = append(log.Entries, entry)
		}
	}
	return log
}

// fuzzReplay replays log once and reports what it allocated.
func fuzzReplay(
	t *testing.T, log replay.Log,
) (replay.Result, uint64) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	opts := replay.Options{Tail: 30 * time.Minute, MaxSteps: 200_000}
	result, err := replay.Run(context.Background(), log,
		withSync(newDependencies(), opts), opts)
	if err != nil {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	return result, after.TotalAlloc - before.TotalAlloc
}

// fuzzVariant moves the namespaced entities of o, other than those of
// the reserved namespaces, to the namespace variant v (zero: none).
func fuzzVariant(
	o inventory.Observation, v byte,
) inventory.Observation {
	if v == 0 {
		return o
	}
	move := func(id inventory.EntityID) inventory.EntityID {
		if id.Namespace != "" && !metaReserved[id.Namespace] {
			id.Namespace += "-v" + string('0'+v)
		}
		return id
	}
	o.Entity = move(o.Entity)
	o.Change.Entity = move(o.Change.Entity)
	targets := make([]inventory.EntityID, len(o.Targets))
	for i, target := range o.Targets {
		targets[i] = move(target)
	}
	o.Targets = targets
	return o
}
