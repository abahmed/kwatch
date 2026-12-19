package app

import (
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
)

// logSlowDetectionOff says once at startup when the slow-connect limit
// cannot apply: a limit at or above the probe timeout is never reached,
// so dependency slow detection is off.
func logSlowDetectionOff(cfg config.ActiveProbeMonitor) {
	if cfg.DependencySlowMs <= 0 || cfg.TimeoutSeconds <= 0 ||
		cfg.DependencySlowMs < cfg.TimeoutSeconds*1000 {
		return
	}
	klog.InfoS("dependency slow detection is off: "+
		"activeProbeMonitor.dependencySlowMs is not below the probe timeout",
		"component", "active-probe", "dependencySlowMs",
		cfg.DependencySlowMs, "timeoutSeconds", cfg.TimeoutSeconds)
}
