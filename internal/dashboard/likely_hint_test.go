package dashboard

import (
	"strings"
	"testing"
)

func TestLikelyHintHoldsNoMeasurement(t *testing.T) {
	for _, bad := range []string{"97.9%", "79%", "model", "AI"} {
		if strings.Contains(likelyHint, bad) {
			t.Errorf("the hint holds %q", bad)
		}
	}
}
