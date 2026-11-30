package app

import (
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/metrics"
)

// telemetryLog keeps a failing heartbeat from logging on every retry. On a
// cluster without internet access the retries settle at one an hour, and an
// error line each time would read as a fault in kwatch. The first failure
// of a kind is logged; repeats of it go to verbosity 2, and the metric
// still counts every one.
type telemetryLog struct {
	reason   string
	failures int
}

// failed counts one failed attempt and logs it when its reason is new. A
// nil log has no memory, so every failure is logged.
func (l *telemetryLog) failed(reason string, err error) {
	metrics.DefaultRegistry().IncTelemetryFailure(reason)
	if l != nil {
		l.failures++
		if l.reason == reason {
			klog.V(2).InfoS("adoption telemetry still failing",
				"reason", reason, "attempts", l.failures,
				"error", err.Error())
			return
		}
		l.reason = reason
	}
	if reason == "network" || reason == "http_status" {
		klog.InfoS("adoption telemetry could not be sent; kwatch "+
			"retries quietly and logs again only when this changes. "+
			"Without internet access set telemetry.enabled=false",
			"reason", reason, "error", err.Error())
		return
	}
	klog.ErrorS(err, "adoption telemetry failed", "reason", reason)
}

// sent clears the failure memory and returns how many attempts failed
// before this success.
func (l *telemetryLog) sent() int {
	if l == nil {
		return 0
	}
	failures := l.failures
	l.reason, l.failures = "", 0
	return failures
}
