package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// oomWithPeak OOM-kills both replicas of api 40 seconds after a start,
// each having used peak bytes of its 64Mi limit in the run before.
func oomWithPeak(f *fixture, peak float64) inventory.EntityID {
	pods := f.workload("shop", "api", 2)
	for _, pod := range pods {
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrMemoryLimit: inventory.Number(64 << 20),
			kube.AttrLastStarted: inventory.Time(t0.Add(time.Minute)),
			kube.AttrLastFinished: inventory.Time(
				t0.Add(time.Minute + 40*time.Second)),
			kube.AttrMemoryPrevPeak: inventory.Number(peak),
		})
		f.fail(containerOf(pod), "OOMKilled", failingH, 2, "")
	}
	return containerOf(pods[0])
}

// An OOM kill soon after start is all the row has: with no reading of
// use near the limit the limit is a likely cause, never a certain one.
func TestMemoryLimitWithoutUseReadingIsNotHigh(t *testing.T) {
	f := newFixture(t)
	effect := oomCase(f, 40*time.Second)
	cause, ok := f.explain().CauseOf(effect)
	if !ok || cause.Row != memoryLimitRow {
		t.Fatalf("cause = %+v, want the memory limit", cause)
	}
	if cause.Confidence >= rootcause.High ||
		cause.Confidence < rootcause.Likely {
		t.Errorf("confidence = %.2f, want likely", cause.Confidence)
	}
}

// A run that used 90% or more of the limit is proof the limit is too
// low: the cause keeps its score and records what it saw.
func TestMemoryLimitWithUseNearLimitIsHigh(t *testing.T) {
	f := newFixture(t)
	effect := oomWithPeak(f, 62<<20)
	cause, ok := f.explain().CauseOf(effect)
	if !ok || cause.Row != memoryLimitRow {
		t.Fatalf("cause = %+v, want the memory limit", cause)
	}
	if cause.Confidence < rootcause.High {
		t.Errorf("confidence = %.2f, want high", cause.Confidence)
	}
	var hit *Contribution
	for i, c := range cause.Contributions {
		if c.Code == rootcause.ProofLimitHit {
			hit = &cause.Contributions[i]
		}
	}
	if hit == nil || hit.Count != 96 {
		t.Errorf("contributions = %+v, want limit-hit at 96%%",
			cause.Contributions)
	}
}

// Use well below the limit is no proof.
func TestMemoryLimitWithLowUseIsNotHigh(t *testing.T) {
	f := newFixture(t)
	effect := oomWithPeak(f, 30<<20)
	cause, _ := f.explain().CauseOf(effect)
	if cause.Confidence >= rootcause.High {
		t.Errorf("confidence = %.2f, want below high", cause.Confidence)
	}
}

// killedRun is one OOM-killed hour-long run of api as kwatch read it:
// its first and highest use of the 64Mi limit, the restarts so far and
// how long before the kill the reading ended.
type killedRun struct {
	first, peak float64
	restarts    int
	gap         time.Duration
}

// longKill OOM-kills both replicas of api at the end of run.
func longKill(f *fixture, run killedRun) inventory.EntityID {
	pods := f.workload("shop", "api", 2)
	killed := t0.Add(time.Hour)
	for _, pod := range pods {
		f.observe(containerOf(pod), map[string]inventory.Value{
			kube.AttrMemoryLimit:     inventory.Number(64 << 20),
			kube.AttrRestarts:        inventory.Number(float64(run.restarts)),
			kube.AttrLastReason:      inventory.Text(reasons.OOMKilled),
			kube.AttrLastStarted:     inventory.Time(t0),
			kube.AttrLastFinished:    inventory.Time(killed),
			kube.AttrMemoryPrevStart: inventory.Number(run.first),
			kube.AttrMemoryPrevPeak:  inventory.Number(run.peak),
			kube.AttrMemoryPrevEnded: inventory.Time(killed.Add(-run.gap)),
		})
		f.fail(containerOf(pod), "OOMKilled", failingH, 2, "")
	}
	return containerOf(pods[0])
}

// TestMemoryLimitEndsLongRunsBegunNearIt: a long run killed at the limit
// blames the limit only when the kills repeat and kwatch read the
// killed run near the limit from its start: a run that climbed to the
// limit may be a leak.
func TestMemoryLimitEndsLongRunsBegunNearIt(t *testing.T) {
	cases := []struct {
		name   string
		run    killedRun
		blamed bool
	}{
		{"need at the limit", killedRun{48 << 20, 62 << 20, 3, 0}, true},
		{"climb to the limit", killedRun{20 << 20, 62 << 20, 3, 0}, false},
		{"peak below the limit", killedRun{48 << 20, 50 << 20, 3, 0}, false},
		{"two kills only", killedRun{48 << 20, 62 << 20, 2, 0}, false},
		{"reading of another run", killedRun{48 << 20, 62 << 20, 3,
			30 * time.Minute}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			effect := longKill(f, tc.run)
			c, ok := f.explain().CauseOf(effect)
			if blamed := ok && c.Row == memoryLimitRow; blamed != tc.blamed {
				t.Fatalf("limit blamed = %v, want %v (cause %+v)",
					blamed, tc.blamed, c)
			}
		})
	}
}
