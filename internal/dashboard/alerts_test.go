package dashboard

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

func alertIncidents() []incident.Incident {
	firing := []incident.AlertEvidence{{Fingerprint: "f", Alertname: "A",
		Status: incident.AlertFiring}}
	return []incident.Incident{
		{ID: "d"},
		{ID: "a", FromAlert: true, Alerts: firing},
		{ID: "b", Alerts: firing},
	}
}

func TestSourceIsDetectedAlertmanagerOrBoth(t *testing.T) {
	keep := func(s string) string { return s }
	got := map[string]string{}
	for _, p := range alertIncidents() {
		got[p.ID] = toListItemWith(p, keep).Source
	}
	if got["d"] != "detected" || got["b"] != "both" {
		t.Fatalf("sources: %v", got)
	}
}

func TestSourceFilterAndFacetAreAdditive(t *testing.T) {
	items := alertIncidents()
	facet := sourceFacet(items)
	if facet["detected"] != 1 || facet["both"] != 1 ||
		facet["alertmanager"] != 1 {
		t.Fatalf("facet: %v", facet)
	}
	q := url.Values{"source": {"both,detected"}, "page": {"1"}}
	want, ok := takeSources(q)
	if !ok || q.Has("source") || q.Get("page") != "1" ||
		len(filterSource(items, want)) != 2 {
		t.Fatalf("filter: %v %v", want, ok)
	}
	if _, ok := takeSources(url.Values{"source": {"nope"}}); ok {
		t.Fatal("unknown source accepted")
	}
}

func TestAlertDetailsAreRedactedAndBounded(t *testing.T) {
	var alerts []incident.AlertEvidence
	for i := range maxAlertRows + 5 {
		alerts = append(alerts, incident.AlertEvidence{
			Alertname: "A", Fingerprint: string(rune('a' + i)),
			Summary: "secret", StartsAt: time.Unix(int64(i), 0)})
	}
	red := func(s string) string { return strings.ReplaceAll(s, "secret", "x") }
	got := alertDetails(incident.Incident{Alerts: alerts}, red)
	if len(got) != maxAlertRows || got[0].Summary != "x" {
		t.Fatalf("details: %d %+v", len(got), got[0])
	}
}
