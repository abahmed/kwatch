package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A pod whose volumes and network are ready and whose containers have not
// started waits for its image alone; any other wait is not called that.
func TestPendingPodSaysItPullsItsImage(t *testing.T) {
	const plain = "Pod has been Pending since it was scheduled"
	const pulling = "Pod is still pulling its image"
	for name, tc := range map[string]struct{ sandbox, state, want string }{
		"only the image is missing": {"True", "ContainerCreating", pulling},
		"a volume is missing":       {"False", "ContainerCreating", plain},
		"an older kubelet":          {"", "ContainerCreating", plain},
		"another wait":              {"True", "PodInitializing", plain},
	} {
		t.Run(name, func(t *testing.T) {
			m := newTestModel()
			pod := newID(kube.KindPod, "ns", "p")
			attrs := map[string]inventory.Value{
				kube.AttrPhase:                    inventory.Text("Pending"),
				kube.AttrCreated:                  inventory.Time(t0),
				kube.AttrStartTime:                inventory.Time(t0),
				kube.ConditionKey("PodScheduled"): inventory.Text("True"),
			}
			if tc.sandbox != "" {
				attrs[kube.ConditionKey("PodReadyToStartContainers")] =
					inventory.Text(tc.sandbox)
			}
			put(m, pod, t0, attrs)
			c := newID(kube.KindContainer, "ns", "p/app")
			put(m, c, t0, map[string]inventory.Value{
				kube.AttrStateReason: inventory.Text(tc.state)})
			relateEntity(m, c, inventory.PartOf, pod)

			got := evaluate(NewPod(PodThresholds{}), m,
				t0.Add(20*time.Minute), pod, nil)

			require.Len(t, got.Findings, 1)
			assert.Equal(t, tc.want, got.Findings[0].Summary)
			assert.Equal(t, tc.want == pulling,
				got.Findings[0].Reason == reasons.ImagePullSlow)
		})
	}
}
