package logclass

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestThreeLetterLevels(t *testing.T) {
	for line, want := range map[string]string{
		"[08:02:07 INF ] sync completed, ERROR count 0":        "info",
		"[2026-01-02 08:02:07.123 +00:00 WRN] slow":            "warn",
		"2026-01-02 08:02:07.123 +00:00 [DBG] cache":           "debug",
		"[FTL] host stopped":                                   "fatal",
		"ERR|boom":                                             "error",
		"[07:08:41 WRN [redacted]] Failed to determine a port": "warn",
		"the INF file is missing":                              "None",
	} {
		assert.Equal(t, want, level(line), line)
	}
}
