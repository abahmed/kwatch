package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A Job blocked on its scheduling objects is a finding once the state
// has lasted; a cleared or brief block is not.
func TestJobSchedulingBlockedMustLast(t *testing.T) {
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		status string
		age    time.Duration
		want   []string
	}{
		"lasting": {"True", time.Hour,
			[]string{reasons.JobSchedulingBlocked}},
		"brief":   {"True", time.Second, nil},
		"cleared": {"False", time.Hour, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			model := newTestModel()
			job := newID(kube.KindJob, "ns", "j")
			put(model, job, now.Add(-tc.age), nil)
			setCondition(model, job, "SchedulingBlocked", tc.status,
				"SchedulingDependencyNotFound", "Workload ns/w not found",
				now.Add(-tc.age))
			entity, _ := model.Entity(job)

			got := Job{}.Detect(testDetectorContext(model, now), entity)

			if tc.want == nil {
				assert.Empty(t, got)
				return
			}
			require.Len(t, got, 1)
			assert.Equal(t, tc.want, findingReasons(got))
		})
	}
}
