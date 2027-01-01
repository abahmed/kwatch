package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLineLevelReadsShortAndLongLevels(t *testing.T) {
	tt := []struct {
		name, line, want string
	}{
		{"short_info_padded",
			"[14:38:09 INF ]     Use sliding invisibility timeout: False.",
			"info"},
		{"short_warning", "[11:31:16 WRN] Cannot calculate distance",
			"warn"},
		{"short_error", "[11:31:16 ERR] Unhandled exception", "error"},
		{"short_fatal", "[11:31:16 FTL] Host terminated", "fatal"},
		{"short_alone", "[DBG] cache miss", "debug"},
		{"short_after_time",
			"2024-01-02 10:00:00.000 +00:00 [WRN] Slow query", "warn"},
		{"short_lead_beats_message_word",
			"[10:00:00 INF] retry [error] cleared", "info"},
		{"json_info",
			`{"level":"info","msg":"healthz check failed"}`, "info"},
		{"logfmt_error", `level=error msg="boom"`, "error"},
		{"klog_warning", "W0102 15:04:05.1 1 x.go:1] slow", "w"},
		{"no_level", "attempt 6 failed, retrying in 10s", ""},
		{"lower_case_is_no_short_level", "[10:00 inf] x", ""},
	}
	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, LineLevel(tc.line))
		})
	}
}

func TestAtLeastWarningKeepsWarningsAndErrors(t *testing.T) {
	for _, level := range []string{"w", "warn", "warning", "error",
		"err", "fatal", "e", "f", "critical"} {
		assert.True(t, AtLeastWarning(level), level)
	}
	for _, level := range []string{"", "info", "debug", "trace", "i",
		"notice"} {
		assert.False(t, AtLeastWarning(level), level)
	}
}
