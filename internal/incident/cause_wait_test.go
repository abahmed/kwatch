package incident

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestAThinCauseWaitsBeforeTheFirstMessage(t *testing.T) {
	const settle = time.Minute
	killed := map[detection.Key]detection.Finding{
		{Reason: reasons.ExitKilled}: {}}
	crash := map[detection.Key]detection.Finding{{Reason: reasons.Error}: {}}
	for name, tt := range map[string]struct {
		p    Incident
		want time.Duration
	}{
		"a kill no one explains": {Incident{Tier: Notify,
			Members: killed}, settle + causeWait},
		"a kill explained": {Incident{Tier: Notify, Members: killed,
			Cause: &rootcause.CauseRecord{Score: 0.9}}, settle},
		"a possible cause": {Incident{Tier: Notify, Members: crash,
			Cause: &rootcause.CauseRecord{Score: 0.4}},
			settle + causeWait},
		"no cause at all": {Incident{Tier: Notify, Members: crash},
			settle},
		"a page": {Incident{Tier: Page, Members: killed}, settle},
	} {
		if got := waitForCause(&tt.p, settle); got != tt.want {
			t.Errorf("%s: settles %v, want %v", name, got, tt.want)
		}
	}
}
