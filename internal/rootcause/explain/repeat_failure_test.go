package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// fixRollout has api crash-looping since minute 2 and a template edit
// at minute 10 whose new pod fails in mode from minute 11. It returns
// the new pod's container.
func fixRollout(f *fixture, mode detection.Mode) inventory.EntityID {
	pods := f.workload("shop", "api", 1)
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
	f.fail(containerOf(pods[0]), detection.ModeCrashLoop, failingH, 2, "")
	rs := inventory.CoreID(kube.KindReplicaSet, "shop", "api-2")
	fresh := inventory.CoreID(kube.KindPod, "shop", "api-2-0")
	f.add(rs, fresh, containerOf(fresh))
	f.relate(rs, inventory.OwnedBy, deploy)
	f.relate(fresh, inventory.OwnedBy, rs)
	f.relate(containerOf(fresh), inventory.PartOf, fresh)
	revisionAt(f, rs, t0.Add(10*time.Minute))
	f.change(deploy, 10, "spec.template.spec.containers[0].image")
	f.fail(containerOf(fresh), mode, failingH, 11, "")
	return containerOf(fresh)
}

// A fix rollout whose new pod fails as the old pods already did is not
// a cause: the workload failed that way before it. One whose new pod
// fails in a new way still is, and so is a scale or a creation never.
func TestFixRolloutRepeatingTheFailureIsNoCause(t *testing.T) {
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "api")
	edit := inventory.Change{Entity: deploy, At: t0.Add(10 * time.Minute),
		Fields: []inventory.FieldChange{{
			Path: "spec.template.spec.containers[0].image", After: "x"}}}
	scale := edit
	scale.Fields = []inventory.FieldChange{{Path: "spec.replicas"}}
	for _, tc := range []struct {
		name   string
		mode   detection.Mode
		change inventory.Change
		repeat bool
	}{
		{"same failure", detection.ModeCrashLoop, edit, true},
		{"new failure", detection.ModeError, edit, false},
		{"scale", detection.ModeCrashLoop, scale, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			fixRollout(f, tc.mode)
			v := newView(f.snapshot())
			if got := v.repeatsEarlierFailure(deploy, tc.change); got !=
				tc.repeat {
				t.Fatalf("repeatsEarlierFailure = %v, want %v", got,
					tc.repeat)
			}
		})
	}
}
