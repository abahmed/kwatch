package detectors

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An evicted program that stops with exit code 0 leaves its pod in the
// phase Succeeded. Only the Evicted event tells it from finished work.
func TestEvictedPodThatExitedCleanlyIsReported(t *testing.T) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, reason string
		want         int
	}{
		{"evicted", reasons.Evicted, 1},
		{"finished", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := inventory.NewModel(inventory.Options{})
			id := inventory.CoreID(kube.KindPod, "shop", "web-1")
			model.Apply(inventory.Observation{Kind: inventory.Observed,
				Entity: id, At: now, Source: "test",
				Attributes: map[string]inventory.Value{
					kube.AttrPhase:     inventory.Text("Succeeded"),
					kube.AttrStartTime: inventory.Time(now)}})
			if tc.reason != "" {
				noteEntity(model, id, tc.reason,
					"Usage of EmptyDir volume exceeds the limit", 1, now)
			}
			e, _ := model.Entity(id)
			got := Pod{}.Detect(detection.Context{Model: model,
				Now: now.Add(time.Minute)}, e)
			if len(got) != tc.want {
				t.Fatalf("findings = %+v, want %d", got, tc.want)
			}
			if tc.want == 1 && got[0].Reason != reasons.Evicted {
				t.Errorf("reason = %s", got[0].Reason)
			}
		})
	}
}
