package health

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

// availability is the code and body of /availabilityz.
func availability(h *HealthServer) (int, string) {
	w := httptest.NewRecorder()
	h.availabilityzHandler(w,
		httptest.NewRequest(http.MethodGet, "/availabilityz", nil))
	return w.Code, w.Body.String()
}

func TestAvailabilityzInReplicaModeNeedsACaughtUpCopy(t *testing.T) {
	const notCaughtUp = "catching up: 42 changes behind"
	cases := map[string]struct {
		role     string
		replica  bool
		caughtUp bool
		license  string
		code     int
		body     string
	}{
		"no replica mode, waiting": {role: "starting",
			code: http.StatusOK, body: "OK"},
		"no replica mode, leading": {role: "leader",
			code: http.StatusOK, body: "OK"},
		"no replica mode, stopped": {role: "stopped",
			code: http.StatusServiceUnavailable, body: "not available"},
		"leader holds the Lease": {role: "leader", replica: true,
			code: http.StatusOK, body: "OK"},
		"standby caught up": {role: "standby", replica: true,
			caughtUp: true, code: http.StatusOK, body: "OK"},
		"standby catching up": {role: "standby", replica: true,
			code: http.StatusServiceUnavailable, body: notCaughtUp},
		"starting, not connected": {role: "starting", replica: true,
			code: http.StatusServiceUnavailable, body: notCaughtUp},
		"stopped with a stale copy": {role: "stopped", replica: true,
			caughtUp: true, code: http.StatusServiceUnavailable,
			body: "not available"},
		"leader without a license": {role: "leader", replica: true,
			license: "not ready: no license key",
			code:    http.StatusServiceUnavailable,
			body:    "not ready: no license key"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			h := &HealthServer{}
			h.SetLeadership(LeadershipStatus{Role: tc.role})
			if tc.replica {
				h.SetStandby(tc.caughtUp, 42)
			}
			h.SetLicenseLine(tc.license)

			code, body := availability(h)
			assert.Equal(t, tc.code, code)
			assert.Equal(t, tc.body, body)
		})
	}
}

// A standby that catches up becomes available and one that falls
// behind again is not.
func TestAvailabilityzFollowsTheCopy(t *testing.T) {
	h := &HealthServer{}
	h.SetLeadership(LeadershipStatus{Role: "standby"})
	h.SetStandby(false, 0)
	code, body := availability(h)
	assert.Equal(t, http.StatusServiceUnavailable, code)
	assert.Equal(t, "catching up: 0 changes behind", body)

	h.SetStandby(true, 0)
	code, _ = availability(h)
	assert.Equal(t, http.StatusOK, code)

	h.SetStandby(false, 7)
	_, body = availability(h)
	assert.Equal(t, "catching up: 7 changes behind", body)

	h.SetLeadership(LeadershipStatus{Role: "leader"})
	code, _ = availability(h)
	assert.Equal(t, http.StatusOK, code, "a leader needs no copy")
}

func TestReplicaReasonsStayInVocabulary(t *testing.T) {
	for _, reason := range []string{"standby_missing",
		"replica_ca_unavailable", "role_label_forbidden",
		"role_label_removed", "replica_repair_forbidden"} {
		assert.Equal(t, reason, normalizeReason(reason))
	}
}
