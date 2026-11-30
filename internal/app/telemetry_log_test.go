package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/config"
)

const telemetryOfflineLine = "adoption telemetry could not be sent"

// A cluster without internet access retries the heartbeat every hour for
// as long as it runs. Only the first failure reaches the default log.
func TestTelemetryOfflineLogsOnceNotEveryRetry(t *testing.T) {
	t.Setenv("CI", "")
	out := captureKlog(t)
	offline := &http.Client{Transport: telemetryRoundTripper{
		err: errors.New("dial tcp: lookup api.kwatch.dev: no such host"),
	}}
	waits := 0
	runner := configureTelemetryRunnerWithOptions(
		config.Telemetry{Enabled: true}, &telemetryStoreStub{},
		"123e4567-e89b-42d3-a456-426614174000", "v1.2.3",
		func() time.Time {
			return time.Date(2026, 9, 21, 12, 0, 0, 0, time.UTC)
		}, offline,
		telemetryRunnerOptions{
			endpoint: "https://telemetry.invalid/heartbeat",
			wait: func(context.Context, time.Duration) bool {
				waits++
				return waits < 12
			},
			jitter: func(delay time.Duration) time.Duration { return delay },
		},
	)
	require.NoError(t, runner(context.Background()))
	klog.Flush()

	text := out.String()
	require.Equal(t, 12, waits)
	require.Equal(t, 1, strings.Count(text, telemetryOfflineLine), text)
	require.NotContains(t, text, "adoption telemetry failed", text)
}

// A new kind of failure is news and is logged; a success clears the
// memory, so the next outage is logged again.
func TestTelemetryLogRepeatsOnlyOnChange(t *testing.T) {
	out := captureKlog(t)
	logs := &telemetryLog{}
	down := errors.New("connection refused")

	logs.failed("network", down)
	logs.failed("network", down)
	logs.failed("http_status", errors.New("status 503"))
	require.Equal(t, 3, logs.sent())
	logs.failed("network", down)
	klog.Flush()

	text := out.String()
	require.Equal(t, 3, strings.Count(text, telemetryOfflineLine), text)
	require.Equal(t, 1, logs.failures)
}
