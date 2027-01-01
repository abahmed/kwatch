package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ownConfig is the watcher running as Deployment "watcher" in "watch".
var ownConfig = Config{OwnNamespace: "watch", OwnWorkload: "watcher"}

// ownWait is the watcher's own pod in namespace "watch" waiting for its
// volume, raised at d after the manager first ran.
func ownWait(t *testing.T, d time.Duration) (*rig, detection.Finding) {
	r := newRig(t, ownConfig)
	r.tick(at(0))
	pod := ownedPod(r, "watcher", "watcher-7d4f9c6b8d-x2k9p")
	wait := sig(pod, reasons.VolumeAttachWaiting, detection.Warning)
	r.raise(at(d), wait)
	return r, wait
}

// Right after kwatch starts, its own pod waiting for its volume is the
// restart itself: no message.
func TestOwnVolumeWaitAtStartIsSilent(t *testing.T) {
	r, _ := ownWait(t, time.Minute)
	wantNone(t, r.tick(at(5*time.Minute)))
	if got := r.only(); got.Tier != Silent {
		t.Fatalf("tier = %v, want silent", got.Tier)
	}
}

// A wait that outlasts the window is news like any other.
func TestOwnVolumeWaitPastTheWindowAlerts(t *testing.T) {
	r, _ := ownWait(t, time.Minute)
	r.tick(at(5 * time.Minute))
	r.tick(at(OwnStartWindow + time.Minute))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told after the window", got.Tier)
	}
}

// Someone else's pod waiting for its volume is not kwatch's restart.
func TestOtherVolumeWaitAtStartAlerts(t *testing.T) {
	r := newRig(t, ownConfig)
	r.tick(at(0))
	pod := inventory.CoreID(kube.KindPod, "shop", "db-0")
	r.raise(at(time.Minute),
		sig(pod, reasons.VolumeAttachWaiting, detection.Warning))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told", got.Tier)
	}
}

// ownedPod is a pod of Deployment deploy in "watch", through a
// ReplicaSet, as Kubernetes records the owners.
func ownedPod(r *rig, deploy, name string) inventory.EntityID {
	d := inventory.NewEntityID("apps", kube.KindDeployment, "watch", deploy)
	rs := inventory.NewEntityID("apps", kube.KindReplicaSet, "watch",
		deploy+"-rs")
	pod := inventory.CoreID(kube.KindPod, "watch", name)
	r.relate(pod, inventory.OwnedBy, rs)
	r.relate(rs, inventory.OwnedBy, d)
	return pod
}

// Another workload in kwatch's own namespace waiting for its volume is
// not kwatch's restart either, nor is any pod when kwatch does not know
// its own workload.
func TestSameNamespaceOtherWorkloadAtStartAlerts(t *testing.T) {
	for name, cfg := range map[string]Config{
		"other workload":  ownConfig,
		"own one unknown": {OwnNamespace: "watch"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, cfg)
			r.tick(at(0))
			pod := ownedPod(r, "watcher-db", "watcher-db-6c9d-q8w2z")
			if name == "own one unknown" {
				pod = ownedPod(r, "watcher", "watcher-7d4f9c6b8d-x2k9p")
			}
			r.raise(at(time.Minute),
				sig(pod, reasons.VolumeAttachWaiting, detection.Warning))
			if got := r.only(); got.Tier == Silent {
				t.Fatalf("tier = %v, want it told", got.Tier)
			}
		})
	}
}

// ownSetPod is a pod of StatefulSet set in "watch", as Kubernetes
// records the owner.
func ownSetPod(r *rig, set, name string) inventory.EntityID {
	s := inventory.NewEntityID("apps", kube.KindStatefulSet, "watch", set)
	pod := inventory.CoreID(kube.KindPod, "watch", name)
	r.relate(pod, inventory.OwnedBy, s)
	return pod
}

// kwatch as a StatefulSet: its new replica waiting for its volume, not
// ready and leaving the StatefulSet unavailable, is its own start.
func TestOwnStatefulSetWaitAtStartIsSilent(t *testing.T) {
	for name, cfg := range map[string]Config{
		"kind known": {OwnNamespace: "watch", OwnWorkload: "watcher",
			OwnKind: kube.KindStatefulSet},
		"kind unknown": ownConfig,
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, cfg)
			r.tick(at(0))
			pod := ownSetPod(r, "watcher", "watcher-1")
			set := inventory.NewEntityID("apps", kube.KindStatefulSet,
				"watch", "watcher")
			r.raise(at(time.Minute),
				sig(pod, reasons.VolumeAttachWaiting, detection.Warning),
				sig(pod, reasons.ContainersNotReady, detection.Warning),
				sig(set, reasons.StsUnavailable, detection.Warning))
			wantNone(t, r.tick(at(5*time.Minute)))
			r.m.mu.Lock()
			defer r.m.mu.Unlock()
			for _, p := range r.m.incidents {
				if p.Tier != Silent {
					t.Fatalf("tier = %v, want silent", p.Tier)
				}
			}
		})
	}
}

// A Deployment of the same name is not kwatch when kwatch runs as a
// StatefulSet.
func TestOwnKindKeepsOtherKindsOut(t *testing.T) {
	r := newRig(t, Config{OwnNamespace: "watch", OwnWorkload: "watcher",
		OwnKind: kube.KindStatefulSet})
	r.tick(at(0))
	pod := ownedPod(r, "watcher", "watcher-7d4f9c6b8d-x2k9p")
	r.raise(at(time.Minute),
		sig(pod, reasons.VolumeAttachWaiting, detection.Warning))
	if got := r.only(); got.Tier == Silent {
		t.Fatalf("tier = %v, want it told", got.Tier)
	}
}
