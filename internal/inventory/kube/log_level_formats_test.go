package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestThreeLetterLevelFormatsAreNoErrors(t *testing.T) {
	for _, line := range []string{
		"[08:02:07 INF ] Sync completed Failed:0",
		"[2026-01-02 08:02:07.123 +00:00 INF] request failed to match",
		"[INF] 0 errors, no timeout",
		"INF connection refused earlier, recovered",
		"INF|retry after timeout",
		"2026-01-02 08:02:07|DBG|cannot cache",
		"2026-01-02T08:02:07Z VRB error count 0",
		"[07:08:41 WRN [redacted]] Failed to determine the https port",
		"WRN retry failed",
	} {
		assert.False(t, IsSampledErrorLine(line), line)
	}
}

func TestThreeLetterErrorLevelsAreErrors(t *testing.T) {
	for _, line := range []string{
		"[08:02:07 ERR] boom", "[FTL] boom", "ERR|boom", "FTL boom",
		"[2026-01-02 08:02:07.123 +00:00 ERR] boom",
	} {
		assert.True(t, IsSampledErrorLine(line), line)
	}
}

func TestLevelTokensNeedTheirPlace(t *testing.T) {
	for _, line := range []string{
		"the INF file failed", "inf failed", "[10:00:00 inf] failed",
		"INFRA failed",
	} {
		assert.Empty(t, LineLevel(line), line)
	}
}

func TestInfoLineIsNotTheFirstErrorLine(t *testing.T) {
	assert.Empty(t, FirstErrorLine([]string{
		"[08:02:07 INF ] Sync completed - Failed:0"}))
}

func TestStackFramesAreNeverSampledErrors(t *testing.T) {
	for _, line := range []string{
		"   at Ns.Errors.Handler.ProcessException(Exception exception)",
		"\tat com.example.ErrorThrower.run(ErrorThrower.java:12)",
		`File "/app/error.py", line 3, in failed`,
		"goroutine 1 [running]:",
		"/app/errors/timeout.go:42 +0x1d",
		"--- End of inner exception stack trace ---",
	} {
		assert.False(t, IsSampledErrorLine(line), line)
		assert.Empty(t, FirstErrorLine([]string{line}), line)
	}
	assert.True(t, IsSampledErrorLine("main.go:42: dial failed"))
}

func TestBurstPrefersTheExceptionHeadOnATie(t *testing.T) {
	w := countErrors([]string{
		"Error while reading object", "Amazon.S3.AmazonS3Exception: Denied",
	}, time.Time{}, "shop")
	key, _ := w.top()
	assert.Equal(t, "Amazon.S3.AmazonS3Exception: Denied", w.shown[key])
}
