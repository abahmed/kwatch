package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// replicaCatchingUp is the watcher's replica in "watch", created at
// made and unready since then while its copy catches up, raised at d.
func replicaCatchingUp(
	t *testing.T, cfg Config, made, d time.Duration,
) *rig {
	r := newRig(t, cfg)
	r.tick(at(0))
	pod := ownSetPod(r, "watcher", "watcher-3")
	r.setAttrs(pod, map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(at(made))})
	container := inventory.CoreID(kube.KindContainer, "watch",
		"watcher-3/app")
	r.relate(container, inventory.PartOf, pod)
	probe := sig(container, reasons.ReadinessProbeFailed,
		detection.Warning)
	unready := sig(pod, reasons.ContainersNotReady, detection.Warning)
	set := sig(inventory.NewEntityID("apps", kube.KindStatefulSet,
		"watch", "watcher"), reasons.StsUnavailable, detection.Warning)
	probe.Since, unready.Since, set.Since = at(made), at(made), at(made)
	r.raise(at(d), probe, unready, set)
	return r
}

var ownSetConfig = Config{OwnNamespace: "watch", OwnWorkload: "watcher",
	OwnKind: kube.KindStatefulSet}

// A new replica of kwatch is unready while it copies the leader's
// state, long after kwatch itself started: not news.
func TestOwnReplicaCatchingUpIsSilent(t *testing.T) {
	r := replicaCatchingUp(t, ownSetConfig, time.Hour,
		time.Hour+3*time.Minute)
	wantNone(t, r.tick(at(time.Hour+5*time.Minute)))
	if got := r.only(); got.Tier != Silent {
		t.Fatalf("tier = %v, want silent", got.Tier)
	}
}

// One that stays unready past the window is news like any other.
func TestOwnReplicaUnreadyPastTheWindowAlerts(t *testing.T) {
	r := replicaCatchingUp(t, ownSetConfig, time.Hour,
		time.Hour+3*time.Minute)
	r.tick(at(time.Hour + 5*time.Minute))
	r.tick(at(time.Hour + OwnStartWindow + time.Minute))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told after the window", got.Tier)
	}
}

// A replica that ran for a day and turns unready is not catching up.
func TestOwnOldReplicaUnreadyAlerts(t *testing.T) {
	r := replicaCatchingUp(t, ownSetConfig, -24*time.Hour,
		time.Hour+3*time.Minute)
	r.tick(at(time.Hour + 5*time.Minute))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told", got.Tier)
	}
}

// Someone else's replica unready is not kwatch catching up.
func TestOtherReplicaUnreadyAlerts(t *testing.T) {
	r := replicaCatchingUp(t, Config{OwnNamespace: "watch",
		OwnWorkload: "other", OwnKind: kube.KindStatefulSet},
		time.Hour, time.Hour+3*time.Minute)
	r.tick(at(time.Hour + 5*time.Minute))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told", got.Tier)
	}
}
