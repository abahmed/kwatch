//go:build browser

package dashboard

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

// With nothing active the releases card is as wide as the status tile,
// and the link follows it.
func TestBrowserOverviewAllClearReleasesFillTheRow(t *testing.T) {
	ans := overviewAnswer(0, 0, 0, true)
	ans["insights"].(map[string]any)["afterChange"] = nil
	srv := listsServer(t, map[string]any{"/api/overview": ans})
	tab := pagingTab(t, srv, 1440, 900, "/", ".ov-rel li")
	got := evalString(t, tab, `(() => {
	  const w = (s) => document.querySelector(s).getBoundingClientRect();
	  const calm = document.querySelector(".ov-calm");
	  const rel = document.querySelector(".ov-rel");
	  return [Math.abs(w(".ov-rel").width - w(".ov-status").width) <= 1,
	    !!(rel.compareDocumentPosition(calm) & 4), !calm.hidden,
	    calm.querySelector("a").getBoundingClientRect().height >= 40,
	  ].join("|");
	})()`)
	if got != "true|true|true|true" {
		t.Errorf("width|link after|link shown|tall link: %s", got)
	}
}

// The first-issues list never cuts a title line, leaves no hole above
// its footer and says how many issues there are while it scrolls.
// It holds too when the rows grow after the first fit, as they do when a
// font arrives late.
func TestBrowserOverviewFirstListCutsNoTitle(t *testing.T) {
	for _, c := range []struct {
		w    int64
		rels int
	}{{1440, 0}, {1440, 2}, {1440, 9}, {375, 3}} {
		srv := listsServer(t, map[string]any{
			"/api/overview": fillAnswer(7, c.rels)})
		tab := pagingTab(t, srv, c.w, 900, "/", ".ov-look")
		time.Sleep(400 * time.Millisecond)
		got := evalString(t, tab, firstListState)
		if got != "whole|true|true" {
			t.Errorf("%d wide, %d releases: %s", c.w, c.rels, got)
		}
		evalString(t, tab, `(() => {
		  document.querySelector(".ov-look").style.fontSize = "21px";
		  document.querySelectorAll(".ov-look li").forEach((li) => {
		    li.style.paddingTop = "19px"; });
		  return "";
		})()`)
		time.Sleep(400 * time.Millisecond)
		if got := evalString(t, tab, firstListState); got != "whole|true|true" {
			t.Errorf("%d wide, %d releases, grown rows: %s", c.w, c.rels, got)
		}
	}
}

// firstListState says whether a title is cut at the lower edge of the
// first-issues list, whether its footer follows it, and whether the
// footer tells how many issues there are while the list scrolls.
const firstListState = `(() => {
		  const box = document.querySelector(".ov-look-scroll");
		  const bottom = box.getBoundingClientRect().bottom;
		  const cut = [...box.querySelectorAll(".ov-title")].some((t) => {
		    const r = t.getBoundingClientRect();
		    const lh = parseFloat(getComputedStyle(t).lineHeight);
		    return r.top < bottom - 1 && r.top + lh > bottom + 1;
		  });
		  const end = document.querySelector(".ov-end");
		  return [cut ? "cut" : "whole",
		    end.getBoundingClientRect().top - bottom <= 16,
		    box.scrollHeight > box.clientHeight + 1 ?
		      end.textContent.startsWith("7 issues") : !end.hidden,
		  ].join("|");
		})()`

// With no alert channel nothing says anyone was alerted or told.
func TestBrowserNoChannelClaimsNoAlert(t *testing.T) {
	ov := overviewAnswer(1, 2, 0, false)
	srv := listsServer(t, map[string]any{"/api/overview": ov,
		"/api/status": map[string]any{"perChannelHealth": []any{},
			"kwatch": map[string]any{"delivery": []any{}}}})
	tab := pagingTab(t, srv, 1440, 900, "/activity", ".ov-stats")
	got := evalString(t, tab, `document.body.textContent.replace(/\s+/g, " ")`)
	for _, bad := range []string{"told", "alerted it", "kwatch alerted"} {
		if strings.Contains(got, bad) {
			i := strings.Index(got, bad)
			t.Errorf("says %q: ...%s...", bad, got[max(0, i-90):i+40])
		}
	}
	for _, want := range []string{"Confirmed",
		"no alert channel is set up, so nothing was sent.",
		"Resolved, confirmed issues", "before kwatch confirmed them."} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q", want)
		}
	}
}

// Every active row says what is wrong in the server's words, with the
// log line in mono; a resolved row says nothing.
func TestBrowserRowsSayWhatIsWrong(t *testing.T) {
	ans := fillAnswer(2, 0)
	rows := ans["lookFirst"].([]any)
	rows[0].(map[string]any)["line"] = "Its image cannot be pulled."
	rows[1].(map[string]any)["line"] = "Its container keeps crashing."
	rows[1].(map[string]any)["logLine"] = "error: connect smtp:25"
	srv := listsServer(t, map[string]any{"/api/overview": ans})
	tab := pagingTab(t, srv, 375, 812, "/", ".ov-look")
	got := evalString(t, tab, `[...document.querySelectorAll(".ov-gist")]
	  .map((g) => g.textContent + "/" + (g.querySelector(".mono.row-log") ?
	    "mono" : "") + "/" + !!g.title).join("|")`)
	want := "Its image cannot be pulled.//true|Its container keeps " +
		"crashing. error: connect smtp:25/mono/true"
	if got != want {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

// The verdict tile says where the issues are, and with no channel that
// nobody was sent them.
func TestBrowserOverviewTileSaysWhereAndUnsent(t *testing.T) {
	for _, c := range []struct {
		channels []any
		span     map[string]any
		want     string
	}{
		{[]any{}, map[string]any{"namespaces": 1, "namespace": "demo"},
			"In demo.|No alert channel is set up, so nobody was sent " +
				"these. Set one up"},
		{[]any{map[string]any{"channel": "slack", "kind": "chat"}},
			map[string]any{"namespaces": 3}, "In 3 namespaces."},
	} {
		ov := overviewAnswer(0, 6, 0, false)
		for k, v := range c.span {
			ov[k] = v
		}
		srv := listsServer(t, map[string]any{"/api/overview": ov,
			"/api/status": map[string]any{"perChannelHealth": c.channels}})
		tab := pagingTab(t, srv, 375, 812, "/", "#ov-say")
		time.Sleep(400 * time.Millisecond)
		got := evalString(t, tab, `[...document.querySelectorAll(
		  ".ov-status .ov-sub")].map((e) => e.textContent).join("|")`)
		if got != c.want {
			t.Errorf("tile = %q, want %q", got, c.want)
		}
	}
}

// At 375x812 the first answer of an issue starts on the first screen,
// with the copy buttons after the header's lines.
func TestBrowserPhoneIssueShowsTheFirstAnswer(t *testing.T) {
	d := saidDetail()
	said := d["summary"].(map[string]any)["said"].(map[string]any)
	said["lines"] = append(said["lines"].([]any), map[string]any{
		"text": "Unable to resolve service for type Example.IClient " +
			"while attempting to activate Example.Worker", "code": true})
	srv := stubIssueServer(t, d)
	tab := pagingTab(t, srv, 375, 812, "/issues/stub-1", ".ds-r-what dd")
	time.Sleep(600 * time.Millisecond)
	got := evalString(t, tab, `(() => {
	  const top = document.querySelector(".ds-r-what").
	    getBoundingClientRect().top;
	  const acts = document.querySelector(".ds-head .d-acts");
	  return [Math.round(top), acts.parentNode.className,
	    acts === acts.parentNode.lastElementChild,
	    !!document.querySelector(".ntf-ask")].join("|");
	})()`)
	p := strings.Split(got, "|")
	if top, _ := strconv.Atoi(p[0]); top >= 520 || p[1] != "ds-head" ||
		p[2] != "true" {
		t.Errorf("top|parent|last|prompt = %s", got)
	}
}

// kwatch health answers first: the verdict tile, listing every item it
// counts, then About with the cluster name among its facts.
func TestBrowserHealthVerdictFirst(t *testing.T) {
	st := healthStatus(healthOpts{memory: 0.4})
	kw := st["kwatch"].(map[string]any)
	kw["clusterName"] = map[string]any{"name": "prod-eu-1",
		"source": "configured"}
	kw["blindSpots"] = []any{map[string]any{"part": "events"},
		map[string]any{"part": "metrics"}}
	srv := stubAPIServer(t, map[string]any{"/api/status": st,
		"/api/coverage": map[string]any{}})
	got := healthText(t, srv, 1440, `(() => {
	  const items = [...document.querySelectorAll(".kp-problems li")];
	  const say = document.querySelector(".ov-say").textContent;
	  const tile = document.querySelector(".ov-tile");
	  const about = document.querySelector(".kp-about");
	  return [items.length, say.includes(items.length + " things"),
	    !!document.querySelector(items[items.length - 1].
	      querySelector("a").getAttribute("href")),
	    !!(tile.compareDocumentPosition(about) & 4),
	    about.textContent.includes("Cluster nameprod-eu-1configured"),
	  ].join("|");
	})()`)
	if got != "2|true|true|true|true" {
		t.Errorf("health = %q", got)
	}
}

// A note sits under its step, a describe command for a name prefix says
// what it matches, and an empty search keeps the tab counts.
func TestBrowserNotesAndEmptySearch(t *testing.T) {
	d := saidDetail()
	d["summary"].(map[string]any)["said"] = nil
	d["fixSteps"] = []any{
		map[string]any{"text": "Read the logs:",
			"command": "kubectl logs deploy/mailer -n demo"},
		map[string]any{"text": "kubectl reads only one pod.",
			"command": "kubectl get pods -n demo", "note": true},
		map[string]any{"text": "Describe them:",
			"command": "kubectl describe pods mailer- -n demo"},
	}
	tab := pagingTab(t, stubIssueServer(t, d), 1440, 900,
		"/issues/stub-1", ".ds-todo")
	got := evalString(t, tab, `(() => {
	  const ol = document.querySelector(".ds-todo");
	  return [ol.children.length, !!ol.querySelector("li .ds-note"),
	    ol.textContent.includes("starts with mailer-.")].join("|");
	})()`)
	if got != "2|true|true" {
		t.Errorf("steps = %q", got)
	}
	srv := listsServer(t, map[string]any{"/api/incidents": listAnswer(false)})
	tab = pagingTab(t, srv, 1440, 900, "/issues?q=zzzz", ".stsw-b")
	time.Sleep(400 * time.Millisecond)
	got = evalString(t, tab, `String([...document.querySelectorAll(
	  ".stsw-b .fc-n")].every((n) => !n.hidden && n.textContent !== ""))`)
	if got != "true" {
		t.Errorf("tab counts hidden or empty")
	}
}

// Activity rows name the issue, and a folded burst names its workloads.
func TestBrowserActivityNamesWhatHappened(t *testing.T) {
	var events []any
	for i := range 7 {
		events = append(events, map[string]any{"id": "i" + strconv.Itoa(i),
			"kind": "started", "at": listAgo(time.Minute),
			"workload": "svc" + strconv.Itoa(i), "namespace": "demo",
			"severity": "notify", "title": "svc" + strconv.Itoa(i) +
				" in demo can't pull its image"})
	}
	srv := listsServer(t, map[string]any{"/api/activity": map[string]any{
		"events": events, "total": len(events)}})
	tab := pagingTab(t, srv, 1440, 900, "/activity", ".act-row")
	got := evalString(t, tab, `[document.querySelector(".act-title").
	  textContent, document.querySelector(".act-fold").textContent].join("|")`)
	p := strings.SplitN(got, "|", 2)
	if !strings.Contains(p[0], "pull its image") ||
		!strings.Contains(p[1], "svc2, svc3, svc4 and 2 more") {
		t.Errorf("activity = %q", got)
	}
}

// With no cause the log line is the last error, not proof of a cause.
func TestBrowserIssuePageCallsALogLineTheLastError(t *testing.T) {
	d := saidDetail()
	sum := d["summary"].(map[string]any)
	sum["said"] = nil
	sum["proof"] = []any{map[string]any{"kind": "log",
		"text": "Last log line", "detail": "dial smtp:25: refused"}}
	why, _ := summaryTexts(t, d)
	if !strings.Contains(why, "Cause not found yet.") ||
		!strings.Contains(why, "Last error: ") ||
		!strings.Contains(why, "dial smtp:25: refused") {
		t.Errorf("Why? = %q", why)
	}
}

// Issues with no send on record are counted apart as confirmed.
func TestBrowserWeekSaysUnprovenAsConfirmed(t *testing.T) {
	ov := overviewAnswer(1, 0, 0, false)
	ov["insights"].(map[string]any)["days"].([]map[string]any)[6]["unproven"] = 3
	srv := listsServer(t, map[string]any{"/api/overview": ov})
	tab := pagingTab(t, srv, 1280, 900, "/activity", ".ov-stat")
	got := evalString(t, tab, `document.querySelector(".ov-stat").textContent`)
	if !strings.Contains(got, "Alerted18") ||
		!strings.Contains(got, "3 more confirmed") {
		t.Errorf("tile = %q", got)
	}
}

// With nothing to show, the Overview and Activity stay whole at both
// widths: no week line, no week block, no sideways scroll.
func TestBrowserEmptyOverviewAndActivity(t *testing.T) {
	srv := listsServer(t, map[string]any{
		"/api/overview": map[string]any{"counts": map[string]any{},
			"lookFirst": []any{}},
		"/api/activity": map[string]any{"events": []any{}}})
	for _, w := range []int64{375, 1440} {
		for _, path := range []string{"/", "/activity"} {
			tab := pagingTab(t, srv, w, 900, path, "h1")
			time.Sleep(400 * time.Millisecond)
			got := evalString(t, tab, `[document.querySelectorAll(
			  ".ov-weekline, .ov-week:not([hidden]), .ov-rel:not([hidden])").
			  length, document.documentElement.scrollWidth <= innerWidth,
			  document.body.textContent.includes("undefined")].join("|")`)
			if got != "0|true|false" {
				t.Errorf("%s at %d: %s", path, w, got)
			}
		}
	}
}
