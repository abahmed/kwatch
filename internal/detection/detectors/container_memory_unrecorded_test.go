package detectors

import (
	"maps"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A bare 137 is the memory limit's only when the pod's own peak reached
// that limit and no other container of the pod could have raised it.
func TestAnUnrecordedMemoryKillIsReadFromThePodsPeak(t *testing.T) {
	const limit = 16 << 20
	waiting := map[string]inventory.Value{
		kube.AttrState: inventory.Text("waiting")}
	ran := map[string]inventory.Value{
		kube.AttrState: inventory.Text("terminated")}
	for name, tt := range map[string]struct {
		peak   float64
		limit  float64
		reason string
		code   float64
		other  map[string]inventory.Value
		pod    string
		want   bool
	}{
		"peak at the limit": {peak: limit + 1, limit: limit, want: true},
		"peak below it":     {peak: limit - 1, limit: limit},
		"no peak read":      {limit: limit},
		"no limit":          {peak: limit},
		"another one ran":   {peak: limit, limit: limit, other: ran},
		"exited by itself":  {peak: limit, limit: limit, code: 1},
		"lost by the kubelet": {peak: limit, limit: limit,
			reason: containerStatusUnknown},
		"evicted": {peak: limit, limit: limit, pod: reasons.Evicted},
	} {
		t.Run(name, func(t *testing.T) {
			if tt.reason == "" {
				tt.reason = "Error"
			}
			if tt.code == 0 {
				tt.code = 137
			}
			if tt.other == nil {
				tt.other = waiting
			}
			m := inventory.NewModel(inventory.Options{})
			pod := inventory.CoreID(kube.KindPod, "default", "pod-1")
			warm := kube.ContainerID("default", "pod-1", "warm")
			app := kube.ContainerID("default", "pod-1", "app")
			put(m, pod, t0, map[string]inventory.Value{
				kube.AttrPodMemoryPeak: inventory.Number(tt.peak),
				kube.AttrReason:        inventory.Text(tt.pod)})
			attrs := killedRun(t0, tt.reason, tt.code)
			maps.Copy(attrs, map[string]inventory.Value{
				kube.AttrInit:        inventory.Bool(true),
				kube.AttrMemoryLimit: inventory.Number(tt.limit)})
			put(m, warm, t0, attrs)
			put(m, app, t0, tt.other)
			link(m, warm, inventory.PartOf, pod)
			link(m, app, inventory.PartOf, pod)
			got := detection.NewRegistry(nil, Container{}).
				Evaluate(m, t0, warm).Findings
			named := len(got) == 1 && got[0].Reason == reasons.OOMKilled
			if named != tt.want {
				t.Fatalf("memory kill = %v, want %v: %+v", named,
					tt.want, got)
			}
		})
	}
}
