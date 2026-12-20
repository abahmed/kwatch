package investigate

import (
	"context"
	"errors"
	"sync"

	"k8s.io/klog/v2"
)

// backendFailed counts, per backend kind, that a failure was already
// said at the default log level.
var backendFailed sync.Map

// noteBackendFailure logs a failed read of a metrics or log backend: at
// V(2) every time, and once per process and kind at V(0), so a backend
// that stopped answering is visible without a flood. A cancelled read
// is the investigation ending, not the backend failing.
func noteBackendFailure(kind string, err error) {
	if err == nil || errors.Is(err, context.Canceled) {
		return
	}
	klog.V(2).InfoS("investigate: backend read failed",
		"backend", kind, "err", err)
	if _, seen := backendFailed.LoadOrStore(kind, true); !seen {
		klog.V(0).InfoS("investigate: backend read failed; further "+
			"failures are logged at -v=2", "backend", kind, "err", err)
	}
}
