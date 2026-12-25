package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
)

// The first failure of an object that only had a finding on trial is
// told like a new incident; one that joins a told failure is an update.
func TestAFailureAfterATrialFindingIsNew(t *testing.T) {
	root := inventory.NewEntityID("apps", "deployment", "shop", "api")
	crash := sig(root, reasons.CrashLoopBackOff, detection.Warning)
	joined := 10 * time.Minute

	r := newRig(t, Config{})
	r.raise(at(0), sig(root, reasons.NodePodNetworkConflict,
		detection.Warning))
	r.tick(at(DefaultSettle))
	r.raise(at(joined), crash)
	wantNone(t, r.tick(at(joined+DefaultSettle-time.Second)))
	wantAction(t, r.tick(at(joined+DefaultSettle)), Announce, "settled")

	r = newRig(t, Config{})
	announced(t, r, sig(root, reasons.ContainersNotReady,
		detection.Warning))
	r.raise(at(joined), crash)
	wantAction(t, r.tick(at(joined)), Update, "material change")
}
