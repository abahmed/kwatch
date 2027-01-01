package health

import (
	"fmt"
	"net/http"

	"k8s.io/klog/v2"
)

// standbyStatus is where a replica's copy of the leader's state stands.
type standbyStatus struct {
	caughtUp bool
	behind   uint64
}

// SetStandby records, in replica mode, whether this replica's copy is
// caught up with the leader and how many changes it is behind. Once it
// was called, /availabilityz answers OK for a replica that does not
// lead only while its copy is caught up.
func (h *HealthServer) SetStandby(caughtUp bool, behind uint64) {
	h.standby.Store(&standbyStatus{caughtUp: caughtUp, behind: behind})
}

// available is the answer of /availabilityz and its text. Outside
// replica mode a pod that leads or waits for the Lease is available for
// a rolling update. In replica mode the leader is available once it
// holds the Lease and a standby once its copy is caught up, so a
// rolling update moves on only when a copy can take over. A license
// that does not let kwatch watch makes the pod unavailable either way.
func (h *HealthServer) available() (bool, string) {
	role := ""
	if status := h.LeadershipStatus(); status != nil {
		role = status.Role
	}
	ok, text := role == "leader" || role == "starting", "not available"
	if standby := h.standby.Load(); standby != nil && role != "leader" {
		ok = standby.caughtUp && role != "stopped" && role != ""
		if !standby.caughtUp {
			text = fmt.Sprintf("catching up: %d changes behind",
				standby.behind)
		}
	}
	if line := h.notReadyText(); line != plainNotReady {
		return false, line
	}
	return ok, text
}

// availabilityzHandler reports whether this Pod is participating in the
// application lifecycle (available). It differs from /readyz: a Pod
// that does not lead is never ready to run monitoring work.
func (h *HealthServer) availabilityzHandler(
	w http.ResponseWriter,
	_ *http.Request,
) {
	ok, text := h.available()
	w.Header().Set("Content-Type", "text/plain")
	if !ok {
		w.WriteHeader(http.StatusServiceUnavailable)
		if _, err := w.Write([]byte(text)); err != nil {
			klog.ErrorS(err, "health: write unavailable response")
		}
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		klog.ErrorS(err, "health: write availability response")
	}
}
