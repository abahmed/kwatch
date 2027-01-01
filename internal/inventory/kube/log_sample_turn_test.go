package kube_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// In a large cluster a workload's turn comes round less often than the
// baseline a burst needs fits in an hour: its windows are kept whatever
// their age, so an error storm is still judged a burst.
func TestLogSampleJudgesBurstsInALargeCluster(t *testing.T) {
	for _, n := range []int{1200, 2000} {
		h := newSampleHarness(t)
		for i := range n {
			h.workload(fmt.Sprintf("w%04d", i), true)
		}
		storm := h.now.Add(3 * time.Hour)
		h.reader.answer = func(c inventory.EntityID) []string {
			if c.Name == "w0000-0/app" && !h.now.Before(storm) {
				return errorLines(60)
			}
			return []string{"info ok"}
		}
		for range 420 { // three and a half hours of rounds
			h.round.Round(context.Background())
			h.now = h.now.Add(30 * time.Second)
		}
		target := inventory.CoreID(kube.KindDeployment, "shop", "w0000")
		pattern, _ := h.sampled(target)
		assert.Contains(t, pattern, "B", "%d workloads: %s", n, pattern)
	}
}
