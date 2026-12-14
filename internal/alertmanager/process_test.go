package alertmanager

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var apiLabels = map[string]string{"alertname": "HighErrorRate",
	"namespace": "shop", "deployment": "api"}

func TestProcessAttachesMatchedAlertsAndSendsEventsOnce(t *testing.T) {
	r := newRig(Options{})
	c := r.proc.Process(group(firing(apiLabels)))
	if c != (Counts{Accepted: 1, Matched: 1}) {
		t.Fatalf("counts: %+v", c)
	}
	for range 10 {
		r.proc.Process(group(firing(apiLabels)))
	}
	if n := len(r.sink.events()); n != 1 {
		t.Fatalf("repeats must send nothing: %d events", n)
	}
}

func TestProcessGroupOfOneDeploymentIsOneBatch(t *testing.T) {
	r := newRig(Options{})
	var alerts []Alert
	for i := range 100 {
		alerts = append(alerts, firing(map[string]string{
			"alertname": fmt.Sprintf("A%d", i), "namespace": "shop",
			"pod": "api-1-a"}))
	}
	c := r.proc.Process(group(alerts...))
	if c.Accepted != 100 || len(r.sink.batches) != 1 {
		t.Fatalf("counts %+v batches %d", c, len(r.sink.batches))
	}
}

func TestProcessCapsAlertsPerRequest(t *testing.T) {
	r := newRig(Options{})
	var alerts []Alert
	for i := range 130 {
		alerts = append(alerts, firing(map[string]string{
			"alertname": fmt.Sprintf("A%d", i), "namespace": "shop",
			"deployment": "api"}))
	}
	c := r.proc.Process(group(alerts...))
	if c.Accepted != 100 || c.Skipped != 30 {
		t.Fatalf("counts: %+v", c)
	}
}

func TestProcessNoWorkloadIsActivityOnly(t *testing.T) {
	r := newRig(Options{})
	c := r.proc.Process(group(firing(map[string]string{
		"alertname": "HostDown", "instance": "10.0.0.5:9100"})))
	if c.Unmatched != 1 || len(r.sink.events()) != 0 {
		t.Fatalf("counts %+v", c)
	}
	act := r.track.Activity()
	if len(act) != 1 || act[0].Reason != ReasonNoLabels {
		t.Fatalf("activity: %+v", act)
	}
	if st := r.track.Status(); st.Unmatched24h != 1 || st.Received24h != 1 {
		t.Fatalf("status: %+v", st)
	}
	if len(r.lines) != 1 || r.lines[0].Result != ResultNoWorkload ||
		r.lines[0].Object != nil || r.lines[0].Incident != nil ||
		r.lines[0].Event != "" && r.lines[0].Event != audit.AlertEvent {
		t.Fatalf("audit: %+v", r.lines)
	}
}

func TestProcessNotFoundNamesTheObject(t *testing.T) {
	r := newRig(Options{})
	r.proc.Process(group(firing(map[string]string{"alertname": "X",
		"namespace": "shop", "deployment": "missing"})))
	if got := r.track.Activity()[0].Reason; got !=
		"shop/missing not found in the cluster kwatch watches." {
		t.Fatalf("reason: %q", got)
	}
	if r.lines[0].Result != ResultNotFound {
		t.Fatalf("audit: %+v", r.lines[0])
	}
}

func TestProcessWatchdogOnlyBeatsTheHeart(t *testing.T) {
	r := newRig(Options{})
	c := r.proc.Process(group(firing(map[string]string{
		"alertname": "Watchdog"})))
	st := r.track.Status()
	if c.Matched+c.Unmatched != 0 || st.LastReceivedAt.IsZero() ||
		st.Received24h != 0 || len(r.track.Activity()) != 0 {
		t.Fatalf("counts %+v status %+v", c, st)
	}
}

func TestProcessAllowlistMissIsSkipped(t *testing.T) {
	r := newRig(Options{Namespaces: []string{"other"}})
	c := r.proc.Process(group(firing(apiLabels)))
	if c.Skipped != 1 || c.Unmatched != 0 || len(r.sink.events()) != 0 {
		t.Fatalf("counts %+v", c)
	}
	if r.lines[0].Result != ResultSkipped {
		t.Fatalf("audit: %+v", r.lines[0])
	}
}

func TestProcessResolvedAfterFiringIsSent(t *testing.T) {
	r := newRig(Options{})
	a := firing(apiLabels)
	r.proc.Process(group(a))
	a.Status = StatusResolved
	c := r.proc.Process(group(a))
	if c.Matched != 1 || len(r.sink.events()) != 2 {
		t.Fatalf("resolved after firing: %+v", c)
	}
}

func TestProcessOverflowIsCountedSkipped(t *testing.T) {
	r := newRig(Options{})
	r.sink.limit = 0
	c := r.proc.Process(group(firing(apiLabels)))
	if c.Skipped != 1 || c.Matched != 0 {
		t.Fatalf("counts %+v", c)
	}
}

func TestProcessRedactsAnnotationsAndKeepsOnlyTheGeneratorHost(t *testing.T) {
	r := newRig(Options{})
	a := firing(apiLabels)
	a.Annotations = map[string]string{"summary": "login failed password=" +
		"hunter2hunter2 for api"}
	a.GeneratorURL = "http://user:pw@prom.monitoring:9090/graph?g0.expr=x"
	r.proc.Process(group(a))
	ev := r.sink.events()[0]
	if strings.Contains(ev.Summary, "hunter2hunter2") ||
		ev.GeneratorHost != "prom.monitoring" {
		t.Fatalf("event: %+v", ev)
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.t.Error("outbound call made")
	return nil, fmt.Errorf("blocked")
}

func TestProcessNeverCallsGeneratorOrExternalURL(t *testing.T) {
	old := http.DefaultTransport
	http.DefaultTransport = failTransport{t}
	defer func() { http.DefaultTransport = old }()
	r := newRig(Options{})
	a := firing(apiLabels)
	a.GeneratorURL = "http://prom.example.invalid/graph"
	pl := group(a)
	pl.ExternalURL = "http://am.example.invalid"
	r.proc.Process(pl)
}

func TestProcessUnmatchedThenMatchedIsDeliveredOnce(t *testing.T) {
	r := newRig(Options{})
	// The deployment is unknown until the inventory syncs.
	l := map[string]string{"alertname": "Late", "namespace": "shop",
		"deployment": "later"}
	r.proc.Process(group(firing(l)))
	if len(r.sink.events()) != 0 {
		t.Fatal("unmatched alert must not be sent")
	}
	m := shopModel()
	m.add(kube.KindDeployment, "shop", "later")
	r.proc.resolver = NewResolver(m)
	r.proc.Process(group(firing(l)))
	r.proc.Process(group(firing(l)))
	if n := len(r.sink.events()); n != 1 {
		t.Fatalf("want one delivery after matching, got %d", n)
	}
}

func TestProcessDroppedEventsAreDeliveredOnTheNextResend(t *testing.T) {
	r := newRig(Options{})
	r.sink.limit = 0
	r.proc.Process(group(firing(apiLabels)))
	r.sink.limit = -1
	c := r.proc.Process(group(firing(apiLabels)))
	if c.Matched != 1 || len(r.sink.events()) != 2 {
		t.Fatalf("counts %+v events %d", c, len(r.sink.events()))
	}
	if n := len(r.sink.batches[0].Events); n != 1 ||
		r.sink.batches[0].Release == nil {
		t.Fatal("batch must carry Release for the consumer")
	}
}

func TestProcessResolvedOfUnknownKeyIsPassedOn(t *testing.T) {
	r := newRig(Options{})
	a := firing(apiLabels)
	a.Status = StatusResolved
	c := r.proc.Process(group(a))
	evs := r.sink.events()
	if c.Accepted != 1 || c.Skipped != 0 || len(evs) != 1 ||
		evs[0].Status != StatusResolved {
		t.Fatalf("counts %+v events %+v", c, evs)
	}
	r.proc.Process(group(a))
	if len(r.sink.events()) != 1 {
		t.Fatal("a repeated resolved notice must not be sent again")
	}
}

func TestClipCutsOnARuneBoundary(t *testing.T) {
	got := clip("aé", 2)
	if got != "a" || !utf8.ValidString(got) {
		t.Fatalf("clip: %q", got)
	}
}

func TestProcessClipsLongIdentifiersAndNames(t *testing.T) {
	r := newRig(Options{})
	long := strings.Repeat("x", 5000)
	a := firing(apiLabels)
	a.Fingerprint = long
	pl := group(a)
	pl.GroupKey = long
	r.proc.Process(pl)
	ev := r.sink.events()[0]
	if len(ev.Fingerprint) > maxFingerprint ||
		len(ev.GroupKey) > maxGroupKey {
		t.Fatalf("unbounded: %d %d", len(ev.Fingerprint), len(ev.GroupKey))
	}
	r.proc.Process(group(firing(map[string]string{"alertname": "X",
		"namespace": "shop", "deployment": long})))
	for _, act := range r.track.Activity() {
		if len(act.Reason) > 400 {
			t.Fatalf("reason unbounded: %d", len(act.Reason))
		}
	}
}
