package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/metrics"
)

func (h *HealthServer) healthzHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	if err := h.livenessError(); err != nil {
		writeNotAlive(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		klog.ErrorS(err, "health: write healthz response")
	}
}

func (h *HealthServer) healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	response := HealthResponse{
		Status:     "ok",
		Components: h.ComponentStatuses(),
		Leadership: publicLeadership(h.LeadershipStatus()),
		Coverage:   h.Coverage(),
		Heartbeat:  h.heartbeatOrNil(),
		License:    h.licenseLine(),
	}
	if degraded := h.ComponentErrors(); len(degraded) > 0 {
		response.Status = "degraded"
		response.Degraded = degraded
	}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		klog.ErrorS(err, "health: encode health response")
	}
}

// publicLeadership is the leadership state /health shows: the role and
// timings, never the pod identity, and a reason from the fixed
// vocabulary.
func publicLeadership(s *LeadershipStatus) *LeadershipStatus {
	if s == nil {
		return nil
	}
	out := *s
	out.Identity = ""
	out.LossReason = normalizeReason(out.LossReason)
	return &out
}

// SetLicenseLine sets what /health says about the license, "" when there
// is nothing to say. /readyz answers with it while it says why kwatch is
// not ready, and so does /availabilityz.
func (h *HealthServer) SetLicenseLine(line string) {
	h.license.Store(&line)
}

func (h *HealthServer) licenseLine() string {
	if line := h.license.Load(); line != nil {
		return *line
	}
	return ""
}

const plainNotReady = "not ready"

// notReadyText is the body of a failing /readyz.
func (h *HealthServer) notReadyText() string {
	if line := h.licenseLine(); strings.HasPrefix(line, plainNotReady) {
		return line
	}
	return plainNotReady
}

// SetReady sets whether /readyz reports ready.
func (h *HealthServer) SetReady(value bool) { h.ready.Store(value) }

// Ready reports whether required monitoring is currently available.
func (h *HealthServer) Ready() bool { return h.ready.Load() }

// SetLeadership records the current election role and updates the leadership
// component without exposing Kubernetes Lease internals.
func (h *HealthServer) SetLeadership(status LeadershipStatus) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	previous := h.leadership
	if status.LastTransition.IsZero() {
		if previous.Role == status.Role &&
			previous.Identity == status.Identity &&
			previous.LossReason == status.LossReason {
			status.LastTransition = previous.LastTransition
		} else if h.clock != nil {
			status.LastTransition = h.clock.Now()
		}
	}
	h.leadership = status
	available := status.Role == "leader"
	state := status.Role
	if state == "leader" {
		state = "running"
	}
	h.setComponentStatusLocked("leadership", ComponentStatus{
		State: state, Available: available,
		Reason: normalizeReason(status.LossReason),
	})
}

// LeadershipStatus returns a detached health snapshot.
func (h *HealthServer) LeadershipStatus() *LeadershipStatus {
	h.componentMu.RLock()
	defer h.componentMu.RUnlock()
	if h.leadership.Role == "" {
		return nil
	}
	status := h.leadership
	return &status
}

// SetLeadershipRenewal records the last successful Lease write for the
// current leader. Stale callbacks cannot update a starting or stopped role.
func (h *HealthServer) SetLeadershipRenewal(renewal time.Time) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	if h.leadership.Role != "leader" {
		return
	}
	h.leadership.LastRenewal = renewal
}

// SetComponentError marks a component as failed with err.
func (h *HealthServer) SetComponentError(name string, err error) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	if h.componentErrors == nil {
		h.componentErrors = make(map[string]string)
	}
	if err == nil {
		delete(h.componentErrors, name)
		h.setComponentStatusLocked(name, ComponentStatus{
			State: "running", Available: true,
		})
		return
	}
	reason := normalizeReason(safeComponentReason(err))
	status := ComponentStatus{
		State: "degraded", Available: false, Reason: reason,
	}
	h.setComponentStatusLocked(name, status)
	h.componentErrors[name] = reason
}

// SetComponentStatus records a non-error diagnostic state, such as an
// optional API that is not installed. It does not make readiness fail.
func (h *HealthServer) SetComponentStatus(
	name, state, reason string,
	available bool,
) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	if h.componentErrors == nil {
		h.componentErrors = make(map[string]string)
	}
	reason = normalizeReason(reason)
	if available && state == "running" {
		delete(h.componentErrors, name)
	}
	// The latest reason always wins: keeping the first one would show a
	// stale cause after the component degraded for a different reason.
	if !available && (state == "degraded" || state == "waiting") {
		h.componentErrors[name] = reason
	}
	h.setComponentStatusLocked(name, ComponentStatus{
		State: state, Available: available, Reason: reason,
	})
}

// ClearComponentStatus forgets a component that is disabled or finished
// its work cleanly, so /health does not show it as running forever.
func (h *HealthServer) ClearComponentStatus(name string) {
	h.componentMu.Lock()
	defer h.componentMu.Unlock()
	delete(h.componentStatus, name)
	delete(h.componentErrors, name)
}

func (h *HealthServer) setComponentStatusLocked(
	name string,
	status ComponentStatus,
) {
	if h.componentStatus == nil {
		h.componentStatus = make(map[string]ComponentStatus)
	}
	previous, exists := h.componentStatus[name]
	changed := !exists || previous.State != status.State ||
		previous.Available != status.Available ||
		previous.Reason != status.Reason
	if changed {
		if status.State == "degraded" &&
			(!exists || previous.State != "degraded") {
			metrics.DefaultRegistry().ComponentDegradations.Add(1)
			// One line per transition into degraded, so the counter
			// always has a name behind it. The reason comes from the
			// small vocabulary of normalizeReason.
			klog.InfoS("health: component degraded",
				"component", name, "reason", status.Reason)
		}
		if h.clock != nil {
			status.LastTransition = h.clock.Now()
		}
	} else {
		status.LastTransition = previous.LastTransition
	}
	h.componentStatus[name] = status
}

// safeComponentReason converts internal failures into a bounded vocabulary.
// Detailed errors stay in logs; health responses are operator-facing status,
// not an error transport.
func safeComponentReason(err error) string {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	}
	message := strings.ToLower(err.Error())
	switch {
	case strings.Contains(message, "cache") &&
		strings.Contains(message, "sync"):
		return "cache_sync_failed"
	case strings.Contains(message, "source") &&
		strings.Contains(message, "config"):
		return "source_not_configured"
	case strings.Contains(message, "stalled"):
		return "component_stalled"
	case strings.Contains(message, "provider") &&
		strings.Contains(message, "shutdown"):
		return "provider_shutdown_timeout"
	case strings.Contains(message, "optional") &&
		strings.Contains(message, "api"):
		return "optional_api_unavailable"
	case strings.Contains(message, "stopped"):
		return "component_stopped"
	default:
		return "component_failed"
	}
}

// normalizeReason keeps status values inside a small, documented vocabulary.
// Callers may report a detailed internal error through logs, but public health
// responses must never become an arbitrary error transport.
func normalizeReason(reason string) string {
	switch reason {
	case "", "cache_sync_failed", "cache_sync_timeout",
		"source_not_configured", "source_configuration_failed",
		"optional_api_unavailable", "discovery_failed", "component_stalled",
		"persistence_restore_failed", "persistence_write_failed",
		"trail_restore_failed",
		"provider_shutdown_timeout", "component_failed", "component_stopped",
		"timeout", "canceled", "rate_limited", "shutdown",
		"leadership_lost", "cache_sync_pending", "watcher_failed",
		"api_unavailable", "api_unreachable", "permission_denied",
		"optional_permission_denied", "storage_reset", "storage_over_cap",
		"heartbeat_failed", "heartbeat_not_configured",
		"config_overlay_invalid",
		"kubelet_unreachable", "kubelet_partially_unreachable",
		"kubelet_certificate_unverified", "kubelet_metrics_api_only",
		"provider_unavailable", "provider_rejected", "provider_rate_limited",
		"license_no_key", "license_invalid", "license_pending",
		"license_refused", "license_ending", "license_expired",
		"license_not_renewed", "license_loop_failing", "handler_panics",
		"heap_pressure":
		return reason
	default:
		if reason == "" {
			return ""
		}
		return "component_failed"
	}
}

// ComponentErrors reports optional monitors that failed or stopped.
func (h *HealthServer) ComponentErrors() map[string]string {
	h.componentMu.RLock()
	defer h.componentMu.RUnlock()
	out := make(map[string]string, len(h.componentErrors))
	for name, message := range h.componentErrors {
		out[name] = message
	}
	return out
}

// ComponentStatuses returns safe diagnostic state for all registered
// components. The returned map is independent of server state.
func (h *HealthServer) ComponentStatuses() map[string]ComponentStatus {
	h.componentMu.RLock()
	defer h.componentMu.RUnlock()
	out := make(map[string]ComponentStatus, len(h.componentStatus))
	for name, status := range h.componentStatus {
		out[name] = status
	}
	return out
}

// readyzHandler reports whether kwatch is watching the cluster. Optional
// component failures remain degraded on /health and do not fail readiness.
func (h *HealthServer) readyzHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	if !h.ready.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		if _, err := w.Write([]byte(h.notReadyText())); err != nil {
			klog.ErrorS(err, "health: write not-ready response")
		}
		return
	}
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		klog.ErrorS(err, "health: write readyz response")
	}
}

// availabilityzHandler reports whether this Pod is participating in the
// application lifecycle. It differs from /readyz: a Pod still
// waiting for the Lease is available for a rolling update but is not ready
// to run monitoring work. A Pod whose license does not let it watch is not
// available either: it runs, and Kubernetes shows it as not ready.
func (h *HealthServer) availabilityzHandler(
	w http.ResponseWriter,
	_ *http.Request,
) {
	status, text := h.LeadershipStatus(), "not available"
	taking := status != nil &&
		(status.Role == "leader" || status.Role == "starting")
	if line := h.notReadyText(); line != plainNotReady {
		taking, text = false, line
	}
	if !taking {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusServiceUnavailable)
		if _, err := w.Write([]byte(text)); err != nil {
			klog.ErrorS(err, "health: write unavailable response")
		}
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte("OK")); err != nil {
		klog.ErrorS(err, "health: write availability response")
	}
}
