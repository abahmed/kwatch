package app

import (
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/status"
)

// The words kwatch uses when no alert destination is configured. They
// live here so the log line, the Event and the dashboard banner (which
// reads status.AlertingNone) are changed in one place.
const (
	noDestinationLog = "no alert destination configured; " +
		"alerts will not be delivered"
	noDestinationReason  = "NoAlertDestination"
	noDestinationMessage = "No alert destination is configured, so no " +
		"alert will be delivered. Add one: " +
		"https://docs.kwatch.dev/providers"
)

// noProvidersNotice is the log line for an installation with no alert
// provider; it is empty when a provider is configured.
func noProvidersNotice(runtime config.RuntimeConfig) string {
	if alertingState(runtime) == "" {
		return ""
	}
	return noDestinationLog
}

// alertingState is status.AlertingNone when nothing would receive an
// alert, else empty.
func alertingState(runtime config.RuntimeConfig) string {
	if len(runtime.Delivery().Providers()) > 0 {
		return ""
	}
	return status.AlertingNone
}

// logNoProviders warns once per generation when nothing would receive an
// alert. A file with no alert section and no file at all look the same
// from outside, so both warn.
func logNoProviders(runtime config.RuntimeConfig) {
	if notice := noProvidersNotice(runtime); notice != "" {
		klog.Warning(notice)
	}
}
