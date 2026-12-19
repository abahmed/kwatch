package dashboard

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// noisyOcc is an earlier occurrence told ago before testEpoch that
// lasted for.
func noisyOcc(ago, lasted time.Duration, page bool) incident.Occurrence {
	at := testEpoch.Add(-ago)
	return incident.Occurrence{Opened: at, Resolved: at.Add(lasted),
		Heard: true, Page: page, Fix: incident.FixNone}
}

// noisyIssue is a resolved issue whose history is occs.
func noisyIssue(id string, tier incident.Tier,
	occs ...incident.Occurrence) incident.Incident {
	p := testIncident(id, "prod", -time.Hour)
	p.Tier = tier
	p.State = incident.Resolved
	p.Resolved = testEpoch.Add(-time.Hour + time.Minute)
	p.Mode = "OOMKilled"
	p.Fix = incident.FixNone
	p.History = occs
	root := p.Root
	p.Members = map[detection.Key]detection.Finding{
		{Entity: root, Reason: "OOMKilled"}: {Entity: root,
			Reason: "OOMKilled"}}
	return p
}

func noRisk(incident.Incident) bool { return false }

func noisyOf(items ...incident.Incident) []InsightNoisy {
	return noisiest(items, testEpoch, func(s string) string { return s },
		noRisk)
}

func TestNoisyBlipsOnOneWorkloadOfferTheNarrowSilenceWithAWarning(
	t *testing.T,
) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, 2*time.Minute, false),
		noisyOcc(20*time.Hour, time.Minute, false),
		noisyOcc(10*time.Hour, 90*time.Second, false))

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyBlips, got[0].Kind)
	assert.Equal(t, 4, got[0].Messages)
	assert.Contains(t, got[0].Evidence, "4 cleared on their own in "+
		"under 3 minutes")
	assert.Contains(t, got[0].Advice, "Fix this workload first.")
	assert.Contains(t, got[0].Advice, "a silence hides it completely")
	assert.Equal(t, "silences:\n  - namespaces: [prod]\n    "+
		"podNamePatterns: [\"^app-a-[a-z0-9]{1,10}-[a-z0-9]{5}$\"]"+
		"\n    reasons: [OOMKilled]\n",
		got[0].Setting)
}

func TestNoisyBlipsOnTwoWorkloadsOfferTheReasonSettingNotASilence(
	t *testing.T,
) {
	mk := func(id string) incident.Incident {
		return noisyIssue(id, incident.Notify,
			noisyOcc(30*time.Hour, 2*time.Minute, false),
			noisyOcc(20*time.Hour, time.Minute, false),
			noisyOcc(10*time.Hour, 90*time.Second, false))
	}

	got := noisyOf(mk("a"), mk("b"))

	require.Len(t, got, 2)
	assert.Equal(t, "severityByReason:\n  OOMKilled: normal\n",
		got[0].Setting)
	assert.Contains(t, got[0].Advice, "noisy on 2 workloads")
	assert.NotContains(t, got[0].Setting, "silences")
}

func TestNoisyPageTierNeverGetsASilence(t *testing.T) {
	p := noisyIssue("a", incident.Page,
		noisyOcc(30*time.Hour, 40*time.Minute, true),
		noisyOcc(20*time.Hour, 40*time.Minute, true))

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.NotContains(t, got[0].Setting, "silences")
	assert.NotContains(t, got[0].Advice, "silence rule")
}

func TestNoisySilenceNeedsAWorkloadAndAReason(t *testing.T) {
	root := inventory.EntityID{Kind: "Pod", Namespace: "prod",
		Name: "web.1"}
	assert.Equal(t, "silences:\n  - namespaces: [prod]\n    "+
		"podNamePatterns: [\"^web\\\\.1$\"]\n    reasons: [X]\n",
		silenceSetting(root, "X"))
	assert.Empty(t, silenceSetting(root, ""))
	root.Kind = "ConfigMap"
	assert.Empty(t, silenceSetting(root, "X"))
	root.Kind = "Deployment"
	root.Namespace = ""
	assert.Empty(t, silenceSetting(root, "X"))
}

func TestNoisyBlipsNextToAPageAreRecurring(t *testing.T) {
	p := noisyIssue("a", incident.Page,
		noisyOcc(30*time.Hour, 40*time.Minute, true),
		noisyOcc(20*time.Hour, time.Minute, false),
		noisyOcc(10*time.Hour, time.Minute, false),
		noisyOcc(5*time.Hour, time.Minute, false))

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
	assert.Empty(t, got[0].Setting)
}

func TestNoisyRiskyBlipsGetNoSetting(t *testing.T) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, time.Minute, false),
		noisyOcc(20*time.Hour, time.Minute, false),
		noisyOcc(10*time.Hour, time.Minute, false))

	got := noisiest([]incident.Incident{p}, testEpoch,
		func(s string) string { return s },
		func(incident.Incident) bool { return true })

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
	assert.Empty(t, got[0].Setting)
	assert.Contains(t, got[0].Advice, "no setting")
}

func TestNoisyCurrentIssueBlamedOnARolloutIsNotSelfCleared(t *testing.T) {
	p := pagedTwice("a", 5*time.Minute)
	p.Cause = &rootcause.CauseRecord{Rule: explain.RuleRollout}

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
}

func TestNoisyLongOccurrencesAreNotBlips(t *testing.T) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, 10*time.Minute, false),
		noisyOcc(20*time.Hour, 10*time.Minute, false),
		noisyOcc(10*time.Hour, 10*time.Minute, false))
	p.Resolved = p.Opened.Add(10 * time.Minute)

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Equal(t, NoisyRecurring, got[0].Kind)
	assert.Equal(t, "Told 4 times in the last 7 days; it keeps "+
		"coming back.", got[0].Evidence)
}

func TestNoisyNeedsThreeMessagesInTheWeek(t *testing.T) {
	two := noisyIssue("two", incident.Page,
		noisyOcc(20*time.Hour, 20*time.Minute, true))
	old := noisyIssue("old", incident.Notify,
		noisyOcc(9*24*time.Hour, time.Minute, false),
		noisyOcc(8*24*time.Hour, time.Minute, false))
	untold := noisyIssue("untold", incident.Notify,
		incident.Occurrence{Opened: testEpoch.Add(-time.Hour)},
		incident.Occurrence{Opened: testEpoch.Add(-2 * time.Hour)},
		incident.Occurrence{Opened: testEpoch.Add(-3 * time.Hour)})
	untold.Announced = time.Time{}

	assert.Empty(t, noisyOf(two, old, untold))
}

func TestNoisyLeavesOutQuietAndDigestIssues(t *testing.T) {
	occs := []incident.Occurrence{
		noisyOcc(30*time.Hour, time.Minute, false),
		noisyOcc(20*time.Hour, time.Minute, false)}
	got := noisyOf(noisyIssue("d", incident.Digest, occs...),
		noisyIssue("s", incident.Silent, occs...))

	assert.Empty(t, got)
}

func TestNoisyRanksByMessagesAndStopsAtFive(t *testing.T) {
	var items []incident.Incident
	for i, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		occs := []incident.Occurrence{
			noisyOcc(30*time.Hour, 10*time.Minute, false),
			noisyOcc(20*time.Hour, 10*time.Minute, false)}
		for range i {
			occs = append(occs, noisyOcc(10*time.Hour,
				10*time.Minute, false))
		}
		items = append(items, noisyIssue(id, incident.Notify, occs...))
	}

	got := noisyOf(items...)

	require.Len(t, got, 5)
	assert.Equal(t, "g", got[0].ID)
	assert.Equal(t, 9, got[0].Messages)
	assert.Equal(t, "c", got[4].ID)
}

func TestNoisyReasonFallsBackToTheFamilyReason(t *testing.T) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, 10*time.Minute, false),
		noisyOcc(20*time.Hour, 10*time.Minute, false))
	p.Members = nil

	got := noisyOf(p)

	require.Len(t, got, 1)
	assert.Contains(t, got[0].Setting, "reasons: [")
	assert.Contains(t, got[0].Setting, "podNamePatterns")
	p.Mode = "NoSuchFamily"
	assert.Empty(t, noisyOf(p)[0].Setting)
}

func TestNoisyIsProOnly(t *testing.T) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, 10*time.Minute, false),
		noisyOcc(20*time.Hour, 10*time.Minute, false))
	pro := newTestServer(p)
	community := newTestServer(p)
	community.opts.Edition = "community"

	assert.Len(t, overviewNoisy(t, pro), 1)
	assert.Empty(t, overviewNoisy(t, community))
	body := get(t, community, "/api/overview").Body.String()
	assert.NotContains(t, body, "noisyWeek")
}

// overviewNoisy reads insights.noisyWeek of /api/overview.
func overviewNoisy(t *testing.T, s *Server) []InsightNoisy {
	t.Helper()
	rec := get(t, s, "/api/overview")
	require.Equal(t, 200, rec.Code, rec.Body.String())
	var got struct {
		Insights struct {
			NoisyWeek []InsightNoisy `json:"noisyWeek"`
		} `json:"insights"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	return got.Insights.NoisyWeek
}

func TestNoisyAPIShape(t *testing.T) {
	p := noisyIssue("a", incident.Notify,
		noisyOcc(30*time.Hour, 2*time.Minute, false),
		noisyOcc(20*time.Hour, time.Minute, false),
		noisyOcc(10*time.Hour, 90*time.Second, false))
	p.Root = inventory.EntityID{Kind: "Deployment",
		Namespace: "prod", Name: "api"}
	rec := get(t, newTestServer(p), "/api/overview")
	var raw struct {
		Insights struct {
			NoisyWeek []map[string]any `json:"noisyWeek"`
		} `json:"insights"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))

	require.Len(t, raw.Insights.NoisyWeek, 1)
	keys := []string{}
	for k := range raw.Insights.NoisyWeek[0] {
		keys = append(keys, k)
	}
	assert.ElementsMatch(t, []string{"id", "title", "kind", "messages",
		"evidence", "advice", "setting"}, keys)
}
