package scenarios

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/scorecard"
)

// The calibration levels count a case at the certainty its message
// tells. A cause that blames only the failing object itself scores in
// the likely range, but no message about it says "likely", so it is
// counted at no level; a cause its message tells as likely stays there.
func TestCalibrationCountsCasesByWording(t *testing.T) {
	cases := map[string]struct {
		saysNoCause bool
		level       string
	}{
		"cronjob-last-run-failed":      {true, scorecard.LevelNone},
		"init-waits-on-broken-service": {true, scorecard.LevelNone},
		"own-log-port-already-in-use":  {false, scorecard.LevelLikely},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			log, e, result := replayScenario(t, labelledDir, name)
			v := judge(e, log, result)
			require.NotEmpty(t, v.cases)
			c := v.cases[0]
			require.Equal(t, scorecard.LevelLikely,
				scorecard.ConfidenceLevel(c.Confidence), "its score")
			assert.Equal(t, want.saysNoCause, c.SaysNoCause)
			assert.Equal(t, want.level, c.CalibrationLevel())
			said := false
			for _, m := range result.Messages {
				text := strings.ToLower(notification.Text(m))
				said = said || strings.Contains(text, "likely")
			}
			assert.Equal(t, !want.saysNoCause, said,
				"a message says likely")
		})
	}
}
