package dashboard

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/status"
)

func readKwatch(t *testing.T, s *Server) (KwatchResponse, string) {
	t.Helper()
	if s.sources.status.Load() == nil {
		s.SetStatus(func() status.Report { return status.Report{} })
	}
	w := getPart(t, s, "/api/status", "kwatch")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var out KwatchResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
	return out, w.Body.String()
}

// Without a send trail the channels are listed with their health, and
// their counts are marked unknown, never zero: "nothing was sent" would
// not be true.
func TestKwatchStatusWithoutSourcesListsOnlyTheChannels(t *testing.T) {
	s := newTestServer()

	got, body := readKwatch(t, s)

	assert.Nil(t, got.Coverage)
	assert.Nil(t, got.StateFile)
	assert.Nil(t, got.Restarts24h)
	assert.Equal(t, 24, got.DeliveryWindowHours)
	assert.Equal(t, []ChannelDelivery{{Name: "Slack", Provider: "slack",
		Kind: channelChat, LastSuccess: testEpoch, NoCounts: true}},
		got.Delivery)
	assert.NotContains(t, body, "failedSendsLastHour")
}

func TestKwatchStatusTotalsTheCoverage(t *testing.T) {
	s := newTestServer()
	s.SetCoverage(func() kube.Coverage {
		return kube.Coverage{
			Namespaces: kube.NamespaceCoverage{All: true, Watched: 34,
				Excluded: 2},
			Kinds: kube.KindCoverage{Watched: 40, Synced: 37,
				Reasons: map[string]int{kube.ReasonPermissionDenied: 3,
					kube.ReasonSyncPending: 2, kube.ReasonWatchBudget: 5}},
			SyncedAt: testEpoch,
		}
	})

	got, _ := readKwatch(t, s)

	require.NotNil(t, got.Coverage)
	assert.Equal(t, KwatchCoverage{Watched: 40, Synced: 37, Total: 48,
		Unreadable: 3, Unsynced: 2, NotWatched: 5, AllNamespaces: true,
		Namespaces: 34, ExcludedNamespaces: 2, SyncedAt: testEpoch},
		*got.Coverage)
}

func TestKwatchStatusServesTheStateFileAndRestarts(t *testing.T) {
	s := newTestServer()
	s.SetSelf(func() (health.SelfReport, bool) {
		stops := []health.SelfStop{{At: testEpoch}, {At: testEpoch}}
		return health.SelfReport{StateFileBytes: 4096, OutboxPending: &one,
			Restarts: stops}, true
	})
	s.SetFailedSince(func(time.Time) int { return 2 })

	got, _ := readKwatch(t, s)
	require.NotNil(t, got.StateFile)
	assert.Equal(t, StateFileStatus{Bytes: 4096}, *got.StateFile,
		"the cap is unknown without the option")
	assert.Equal(t, 2, *got.Restarts24h)
	assert.Equal(t, 1, *got.OutboxPending)
	assert.Equal(t, 2, *got.FailedSendsLastHour)

	s.opts.StateCapBytes = 512 << 20
	got, _ = readKwatch(t, s)
	assert.Equal(t, StateFileStatus{Bytes: 4096, CapBytes: 512 << 20,
		CapKnown: true}, *got.StateFile)
}

func TestKwatchStatusCountsTheLastDaysSendsPerChannel(t *testing.T) {
	trails := map[string][]DeliveryAttempt{
		"a": {
			{At: testEpoch.Add(-25 * time.Hour), Channel: "slack",
				Result: "ok"},
			{At: testEpoch.Add(-time.Hour), Channel: "slack", Result: "ok"},
			{At: testEpoch.Add(-time.Hour), Channel: "pagerduty",
				Result: "failed", Keyed: true},
			{At: testEpoch.Add(-time.Hour), Result: "carried"},
		},
		"b": {
			{At: testEpoch.Add(-time.Minute), Channel: "slack",
				Result: "retrying"},
			{At: testEpoch.Add(-time.Minute), Channel: "email",
				Result: "ok"},
		},
	}
	s := newTestServer(issueAt("a", "x", incident.Notify, time.Hour),
		issueAt("b", "x", incident.Notify, time.Hour))
	s.SetDeliveryTrail(func(id string) []DeliveryAttempt {
		return trails[id]
	})

	got, _ := readKwatch(t, s)

	assert.Equal(t, []ChannelDelivery{
		{Name: "Email", Provider: "email", Kind: channelEmail, Sent: 1},
		{Name: "PagerDuty", Provider: "pagerduty", Kind: channelPager,
			Failed: 1},
		{Name: "Slack", Provider: "slack", Kind: channelChat, Sent: 1,
			Retrying: 1, LastSuccess: testEpoch},
	}, got.Delivery)
}

func TestKwatchStatusNeedsAuthAndGet(t *testing.T) {
	s := newTestServer()

	assert.Equal(t, http.StatusUnauthorized,
		call(t, s, http.MethodGet, "/api/status", "").Code)
	assert.Equal(t, http.StatusMethodNotAllowed,
		call(t, s, http.MethodPost, "/api/status", testToken).Code)
}

// A provider the delivery health names in lower case and the send
// trail capitalized is one channel, with both its sends and health.
func TestChannelDeliveriesMergeProviderCase(t *testing.T) {
	health := []ChannelHealth{{Channel: "slack", LastSuccess: testEpoch}}
	items := []incident.Incident{{ID: "inc-1"}}
	trail := func(string) []DeliveryAttempt {
		return []DeliveryAttempt{{At: testEpoch, Channel: "Slack",
			Result: deliveredOK}}
	}
	got := channelDeliveries(health, items, trail, testEpoch)
	if len(got) != 1 || got[0].Sent != 1 ||
		!got[0].LastSuccess.Equal(testEpoch) {
		t.Fatalf("channels: %+v", got)
	}
}

// The cause self-check's likely misses reach the kwatch page.
func TestKwatchStatusCarriesTheLikelyMisses(t *testing.T) {
	s := newTestServer()
	miss := status.LikelyMiss{ID: "inc-1", Rule: "rollout",
		Root: "deployment/shop/api", Other: "configmap/shop/settings",
		Change: "config", Opened: testEpoch,
		Resolved:    testEpoch.Add(time.Hour),
		ExportSince: testEpoch.Add(-10 * time.Minute),
		ExportUntil: testEpoch.Add(70 * time.Minute)}
	s.SetStatus(func() status.Report {
		return status.Report{At: testEpoch,
			LikelyMisses: []status.LikelyMiss{miss}}
	})

	got, _ := readKwatch(t, s)

	require.Len(t, got.LikelyMisses, 1)
	assert.Equal(t, "inc-1", got.LikelyMisses[0].ID)
	assert.True(t, got.LikelyMisses[0].ExportUntil.Equal(miss.ExportUntil))
}

func TestStatusCarriesAFailingChannelForTheBanner(t *testing.T) {
	s := newTestServer()
	s.SetStatus(func() status.Report { return status.Report{} })
	s.SetDeliveryHealth(func() []ChannelHealth {
		return []ChannelHealth{{Channel: "slack", Failing: true,
			Since: testEpoch, Problem: "it isn't answering", Waiting: 12}}
	})
	w := get(t, s, "/api/status")
	require.Equal(t, http.StatusOK, w.Code)
	var got StatusResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Len(t, got.PerChannelHealth, 1)
	c := got.PerChannelHealth[0]
	assert.True(t, c.Failing)
	assert.Equal(t, 12, c.Waiting)
	assert.Equal(t, "it isn't answering", c.Problem)
}

// Each channel says how it reaches people, so the page says "on-call"
// only when a pager is connected.
func TestStatusSaysEachChannelsKind(t *testing.T) {
	s := newTestServer()
	s.SetStatus(func() status.Report { return status.Report{} })
	s.SetDeliveryHealth(func() []ChannelHealth {
		return []ChannelHealth{{Channel: "slack"}, {Channel: "pagerduty"},
			{Channel: "webhook"}}
	})
	got, _ := readStatus(t, s)
	kinds := map[string]string{}
	for _, c := range got.PerChannelHealth {
		kinds[c.Type] = c.Kind
	}
	assert.Equal(t, map[string]string{"slack": "chat",
		"pagerduty": "pager", "webhook": "webhook"}, kinds)
}

// The page says "on-call" when any channel's kind is pager: Datadog
// alone does, issue trackers alone do not.
func TestStatusPagerKindFollowsWhoPagesAPerson(t *testing.T) {
	cases := map[string]struct {
		channels []string
		pager    bool
	}{
		"datadog only": {[]string{"datadog"}, true},
		"trackers only": {[]string{"github", "jira", "servicenow"},
			false},
	}
	for name, tc := range cases {
		s := newTestServer()
		s.SetStatus(func() status.Report { return status.Report{} })
		s.SetDeliveryHealth(func() []ChannelHealth {
			var out []ChannelHealth
			for _, c := range tc.channels {
				out = append(out, ChannelHealth{Channel: c})
			}
			return out
		})
		got, _ := readStatus(t, s)
		pager := false
		for _, c := range got.PerChannelHealth {
			pager = pager || c.Kind == channelPager
		}
		assert.Equal(t, tc.pager, pager, name)
	}
}
