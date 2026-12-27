package app

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/clock"
	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/license"
)

func TestLicenseHealthSaysWhyNothingIsWatched(t *testing.T) {
	now := time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC)
	late := activeAt(now)
	late.RenewedAt = now.Add(-4 * licenseDay)
	ending := activeAt(now)
	ending.State, ending.Verdict = license.StateEnding, license.VerdictRevoked
	ending.StopsAt = now.Add(2 * licenseDay)
	cases := map[string]struct {
		st                  license.Status
		state, reason, line string
	}{
		"no key": {license.Status{State: license.StateNoKey},
			"degraded", "license_no_key", "not ready: no license key; run " +
				"the installer or set the license Secret"},
		"bad key": {license.Status{State: license.StateInvalid},
			"degraded", "license_invalid", "not ready: its license key is " +
				"not valid. Run the installer and paste the key again."},
		"no answer": {license.Status{State: license.StatePending},
			"waiting", "license_pending",
			"not ready: cannot reach api.kwatch.dev:443; retrying"},
		"refused": {license.Status{State: license.StateRefused,
			Verdict: license.VerdictKeyReplaced},
			"degraded", "license_refused", "not ready: its license key " +
				"was replaced. Run the installer and paste the new key."},
		"ending": {ending, "degraded", "license_ending",
			"watching until 10 March: its license was revoked. Write to " +
				"support@kwatch.dev."},
		"not renewed": {late, "degraded", "license_not_renewed",
			"license not renewed since 4 March; running until 11 May"},
		"active": {activeAt(now), "running", "", ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			server := health.NewHealthServerWithClock(
				config.HealthCheck{}, clock.RealClock{})
			l := &licenseSession{deps: &serverDeps{healthServer: server}}
			l.reportHealth(tc.st)
			got := server.ComponentStatuses()[licenseComponent]
			require.Equal(t, tc.state, got.State)
			require.Equal(t, tc.reason, got.Reason)
			require.Equal(t, tc.line, licenseLine(tc.st))
		})
	}
}
