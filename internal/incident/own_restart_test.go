package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// kwatch restarts itself, with exit code 0, to apply a changed
// configuration. Twice in a few minutes puts its container in back-off,
// which is no news. A crash, a liveness kill, a back-off long after the
// start and another workload's clean exits are.
func TestOnlyItsOwnPlannedRestartIsSilent(t *testing.T) {
	for name, c := range map[string]struct {
		workload string
		reason   string
		code     float64
		after    time.Duration
		silent   bool
	}{
		"its own restart": {"watcher", reasons.CrashLoopBackOff, 0,
			time.Second, true},
		"a crash": {"watcher", reasons.CrashLoopBackOff, 2,
			time.Second, false},
		"a liveness kill": {"watcher", reasons.LivenessKilled, 0,
			time.Second, false},
		"long after the start": {"watcher", reasons.CrashLoopBackOff, 0,
			OwnStartWindow + time.Minute, false},
		"another workload": {"db", reasons.CrashLoopBackOff, 0,
			time.Second, false},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, ownConfig)
			r.tick(at(0))
			pod := ownedPod(r, c.workload, c.workload+"-x2k9p")
			box := inventory.CoreID(kube.KindContainer, "watch",
				pod.Name+"/main")
			r.relate(box, inventory.PartOf, pod)
			r.setAttrs(box, map[string]inventory.Value{
				kube.AttrLastExitCode: inventory.Number(c.code)})
			r.raise(at(c.after), sig(box, c.reason, detection.Critical))
			r.tick(at(c.after + 2*time.Minute))
			if got := r.only().Tier; (got == Silent) != c.silent {
				t.Fatalf("tier = %v, want silent %v", got, c.silent)
			}
		})
	}
}
