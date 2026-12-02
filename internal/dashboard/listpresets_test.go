package dashboard

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// presetIssues are bucketIssues, an acknowledged urgent issue and one
// that started 13 hours before testEpoch (noon): yesterday, in UTC.
func presetIssues() []incident.Incident {
	acked := testIncident("acked", "shop", -2*time.Hour)
	acked.Tier = incident.Page
	acked.Ack = &incident.Ack{On: inventory.CoreID("deployment", "shop",
		"app-acked")}
	late := testIncident("late", "shop", -13*time.Hour)
	return append(bucketIssues(), acked, late)
}

func presetList(t *testing.T, q url.Values) ListResponse {
	t.Helper()
	req, err := parseListRequest(q, testEpoch)
	require.NoError(t, err)
	return buildList(req, presetIssues(), testEpoch,
		func(s string) string { return s })
}

// Each quick view's count is the total of the list its own query
// shows, whatever the filters of the request that asked.
func TestPresetCountsMatchEachPresetsList(t *testing.T) {
	got := presetList(t, url.Values{"presetCounts": {"true"},
		"status": {"resolved"}, "q": {"nothing-matches"}})
	require.Len(t, got.PresetCounts, len(listPresets))
	for _, p := range listPresets {
		q := url.Values{}
		for k, v := range p.query {
			q[k] = v
		}
		if p.id == presetToday {
			q.Set("startedAfter", "12h")
		}
		want := presetList(t, q).Total
		assert.Equal(t, want, got.PresetCounts[p.id], p.id)
	}
	assert.Equal(t, map[string]int{"unacked": 4, "today": 4, "long": 2,
		"cleanup": 2, "resolved": 1, "ongoing": 1, "stopped": 0},
		got.PresetCounts)
	assert.Equal(t, 0, got.Total)
}

// "New today" counts from the reader's midnight when the page sends
// it; without it, from midnight UTC.
func TestPresetCountsTodayFollowsTheReader(t *testing.T) {
	got := presetList(t, url.Values{"presetCounts": {"true"},
		"todayStart": {"14h"}})
	assert.Equal(t, 5, got.PresetCounts[presetToday])
}

// Without ?presetCounts=true the response has no presetCounts, and a
// value the API doesn't know answers 400.
func TestPresetCountsOnlyWhenAsked(t *testing.T) {
	s := newTestServer(presetIssues()...)
	w := get(t, s, "/api/incidents")
	require.Equal(t, http.StatusOK, w.Code)
	assert.NotContains(t, w.Body.String(), "presetCounts")
	w = get(t, s, "/api/incidents?presetCounts=true")
	require.Equal(t, http.StatusOK, w.Code)
	assert.Equal(t, 2, decodeList(t, w.Body.String()).PresetCounts["long"])
	for _, bad := range []string{"presetCounts=yes",
		"presetCounts=true&todayStart=-1h"} {
		w = get(t, s, "/api/incidents?"+bad)
		assert.Equal(t, http.StatusBadRequest, w.Code, bad)
	}
}
