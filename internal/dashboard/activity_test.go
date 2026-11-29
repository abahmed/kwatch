package dashboard

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/redact"
)

func before(d time.Duration) time.Time { return testEpoch.Add(-d) }

func activityLine(r ActivityResponse) string {
	parts := make([]string, 0, len(r.Events))
	for _, e := range r.Events {
		parts = append(parts, e.ID+":"+e.Kind+"@"+
			testEpoch.Sub(e.At).String())
	}
	return strings.Join(parts, " ")
}

func TestActivityDerivesNewUrgentReopenedAndResolved(t *testing.T) {
	fresh := testIncident("f", "shop", -10*time.Minute)
	fresh.Occurrences = []time.Time{fresh.Opened}
	paged := testIncident("p", "service-i", -3*time.Hour)
	paged.Tier = incident.Page
	paged.Timeline = []incident.Event{
		{At: before(2 * time.Hour), Text: "still failing: paging again"},
		{At: before(5 * time.Minute), Text: "still failing: paging again"},
		{At: before(4 * time.Minute), Text: "acknowledged on x"}}
	back := testIncident("b", "service-a", -20*time.Minute)
	back.Occurrences = []time.Time{before(5 * time.Hour), back.Opened}
	back.History = []incident.Occurrence{{Opened: before(5 * time.Hour),
		Resolved: before(30 * time.Minute)}}
	done := testIncident("d", "service-a", -2*time.Hour)
	done.State, done.Resolved = incident.Resolved, before(time.Minute)
	moved := testIncident("m", "service-a", -2*time.Hour)
	moved.State, moved.Resolved = incident.Resolved, before(time.Minute)
	moved.SupersededBy = "f"
	quiet := testIncident("q", "service-a", -time.Minute)
	quiet.Tier = incident.Silent
	items := []incident.Incident{fresh, paged, back, done, moved, quiet}

	hour := buildActivity(items, testEpoch, time.Hour, redact.Evidence, true)
	want := "d:resolved@1m0s p:urgent@5m0s f:new@10m0s " +
		"b:reopened@20m0s b:resolved@30m0s"
	if got := activityLine(hour); got != want || hour.Total != 5 {
		t.Errorf("1h = %q (%d), want %q", got, hour.Total, want)
	}
	day := buildActivity(items, testEpoch, 24*time.Hour, redact.Evidence, true)
	want = want + " d:new@2h0m0s m:new@2h0m0s p:urgent@2h0m0s " +
		"p:new@3h0m0s b:new@5h0m0s"
	if got := activityLine(day); got != want {
		t.Errorf("24h = %q, want %q", got, want)
	}
	if e := hour.Events[1]; e.Title != "Deployment app-p in service-i" ||
		e.Severity != "page" || e.Namespace != "service-i" ||
		e.Workload != "app-p" || e.WorkloadKind != "Deployment" ||
		e.State != "open" {
		t.Errorf("event = %+v", e)
	}
}

func TestActivityShowsARecurrenceOnce(t *testing.T) {
	first := testIncident("a1", "shop", -50*time.Minute)
	first.Occurrences = []time.Time{first.Opened}
	first.State, first.Resolved = incident.Resolved, before(40*time.Minute)
	again := first
	again.ID, again.Previous = "a2", "a1"
	again.State, again.Resolved = incident.Open, time.Time{}
	again.Opened = before(10 * time.Minute)
	again.Occurrences = []time.Time{first.Opened, again.Opened}
	again.History = []incident.Occurrence{{Opened: first.Opened,
		Resolved: first.Resolved}}
	got := activityLine(buildActivity([]incident.Incident{again, first},
		testEpoch, time.Hour, redact.Evidence, true))
	want := "a2:reopened@10m0s a1:resolved@40m0s a1:new@50m0s"
	if got != want {
		t.Errorf("activity = %q, want %q", got, want)
	}
}

func TestActivityKeepsTheNewestTwentyInAFixedOrder(t *testing.T) {
	items := make([]incident.Incident, 0, 30)
	for i := range 30 {
		p := testIncident("i"+strconv.Itoa(i), "ns", -time.Minute)
		p.Occurrences = []time.Time{p.Opened}
		items = append(items, p)
	}
	r := buildActivity(items, testEpoch, time.Hour, redact.Evidence,
		true).newest(maxActivity)
	again := buildActivity(append(items[15:], items[:15]...), testEpoch,
		time.Hour, redact.Evidence, true).newest(maxActivity)
	if r.Kinds[activityNew] != 30 {
		t.Errorf("kinds count the whole window: %v", r.Kinds)
	}
	if len(r.Events) != maxActivity || r.Total != 30 ||
		activityLine(r) != activityLine(again) {
		t.Fatalf("%d of %d, stable %v", len(r.Events), r.Total,
			activityLine(r) == activityLine(again))
	}
	if r.Events[0].ID != "i0" || r.Events[1].ID != "i1" {
		t.Errorf("ties not by ID: %q", activityLine(r))
	}
}

func TestActivityHandlerValidatesSinceAndTagsTheBody(t *testing.T) {
	p := testIncident("a", "shop", -10*time.Minute)
	p.Occurrences = []time.Time{p.Opened}
	s := newTestServer(p)
	for _, path := range []string{"/api/activity?since=2h",
		"/api/activity?since=1h&since=24h", "/api/activity?since=1d"} {
		w := get(t, s, path)
		if w.Code != http.StatusBadRequest ||
			!strings.Contains(w.Body.String(), `"param":"since"`) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	w := get(t, s, "/api/activity")
	var r ActivityResponse
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil ||
		w.Code != 200 || r.Since != "1h" || len(r.Events) != 1 {
		t.Fatalf("default: %d %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "root") {
		t.Errorf("internal fields leaked: %s", w.Body.String())
	}
	tag := get(t, s, "/api/activity?since=24h").Header().Get("ETag")
	rec := getIfNoneMatch(t, s, "/api/activity?since=24h", tag)
	if tag == "" || rec.Code != http.StatusNotModified {
		t.Errorf("If-None-Match %q: %d", tag, rec.Code)
	}
}

func TestActivityNeedsAuthAndAPipeline(t *testing.T) {
	s := newTestServer()
	if w := call(t, s, http.MethodGet, "/api/activity", ""); w.Code !=
		http.StatusUnauthorized {
		t.Errorf("without a token: %d", w.Code)
	}
	if w := call(t, s, http.MethodPost, "/api/activity",
		testToken); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	s.SetIncidents(nil)
	if w := get(t, s, "/api/activity"); w.Code !=
		http.StatusServiceUnavailable {
		t.Errorf("without a pipeline: %d", w.Code)
	}
}

func TestActivityEventJSONCarriesWorkloadKindWhenKnown(t *testing.T) {
	p := testIncident("k", "shop", -10*time.Minute)
	p.Occurrences = []time.Time{p.Opened}
	out := buildActivity([]incident.Incident{p}, testEpoch, time.Hour,
		redact.Evidence, true)
	body, err := json.Marshal(out.Events[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"workloadKind":"Deployment"`) {
		t.Errorf("event JSON = %s", body)
	}
	body, _ = json.Marshal(ActivityEvent{})
	if strings.Contains(string(body), "workloadKind") {
		t.Errorf("empty kind not omitted: %s", body)
	}
}

// Changes nobody was told about (an issue that settled before
// alerting, and its resolve) are left out unless asked for, and
// counted either way; an earlier occurrence counts as told when it was
// heard.
func TestActivityLeavesOutChangesNobodyWasToldAbout(t *testing.T) {
	told := testIncident("t", "shop", -10*time.Minute)
	told.Occurrences = []time.Time{told.Opened}
	blip := testIncident("q", "shop", -20*time.Minute)
	blip.Announced = time.Time{}
	blip.Occurrences = []time.Time{blip.Opened}
	blip.State, blip.Resolved = incident.Resolved, before(19*time.Minute)
	back := testIncident("b", "service-a", -5*time.Minute)
	back.Occurrences = []time.Time{before(50 * time.Minute),
		before(40 * time.Minute), back.Opened}
	back.History = []incident.Occurrence{
		{Opened: before(50 * time.Minute), Resolved: before(45 * time.Minute),
			Heard: true},
		{Opened: before(40 * time.Minute), Resolved: before(35 * time.Minute)},
	}
	items := []incident.Incident{told, blip, back}

	r := buildActivity(items, testEpoch, time.Hour, redact.Evidence, false)
	want := "b:reopened@5m0s t:new@10m0s b:resolved@45m0s b:new@50m0s"
	if got := activityLine(r); got != want || r.Total != 4 ||
		r.Untold != 4 || r.WithUntold {
		t.Errorf("default = %q (total %d, untold %d), want %q", got,
			r.Total, r.Untold, want)
	}
	all := buildActivity(items, testEpoch, time.Hour, redact.Evidence, true)
	if all.Total != 8 || all.Untold != 4 || !all.WithUntold {
		t.Fatalf("with untold: total %d, untold %d", all.Total, all.Untold)
	}
	for _, e := range all.Events {
		quiet := e.ID == "q" || (e.ID == "b" && (e.At.Equal(
			before(40*time.Minute)) || e.At.Equal(before(35*time.Minute))))
		if e.Untold != quiet {
			t.Errorf("%s %s@%s untold = %v", e.ID, e.Kind,
				testEpoch.Sub(e.At), e.Untold)
		}
	}
}

func TestActivityHandlerTakesUntold(t *testing.T) {
	blip := testIncident("q", "shop", -10*time.Minute)
	blip.Announced = time.Time{}
	blip.Occurrences = []time.Time{blip.Opened}
	s := newTestServer(blip)
	for _, path := range []string{"/api/activity?untold=yes",
		"/api/activity?untold=1&untold=0"} {
		w := get(t, s, path)
		if w.Code != http.StatusBadRequest ||
			!strings.Contains(w.Body.String(), `"param":"untold"`) {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	for path, n := range map[string]int{"/api/activity": 0,
		"/api/activity?untold=0": 0, "/api/activity?untold=1": 1} {
		var r ActivityResponse
		w := get(t, s, path)
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil ||
			len(r.Events) != n || r.Untold != 1 {
			t.Errorf("%s: %d events, untold %d", path, len(r.Events),
				r.Untold)
		}
	}
}

func TestActivityWeekWindowReachesOlderChanges(t *testing.T) {
	p := testIncident("old", "shop", -3*24*time.Hour)
	p.Occurrences = []time.Time{p.Opened}
	s := newTestServer(p)
	for since, want := range map[string]int{"24h": 0, "7d": 1} {
		w := get(t, s, "/api/activity?since="+since)
		var r ActivityResponse
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil ||
			w.Code != http.StatusOK || r.Since != since ||
			len(r.Events) != want {
			t.Errorf("%s: %d %s", since, w.Code, w.Body.String())
		}
	}
}
