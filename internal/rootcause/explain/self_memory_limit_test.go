package explain

import (
	"testing"
	"time"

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
