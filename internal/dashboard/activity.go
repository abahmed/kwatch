package dashboard

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/health"
	"github.com/abahmed/kwatch/internal/incident"
)

// maxActivity is how many events /api/activity returns by default: the
// newest. ?limit= asks for more ("Show more"), up to maxActivityLimit.
const (
	maxActivity      = 20
	maxActivityLimit = 200
)

// activityWindows are the ?since= values /api/activity accepts; empty
// is the first.
var activityWindows = map[string]time.Duration{
	"":    time.Hour,
	"1h":  time.Hour,
	"24h": 24 * time.Hour,
	// A week: as far back as kwatch keeps resolved issues. The events
	// are bounded by maxSimilarScan issues and ?limit=.
	"7d": 7 * 24 * time.Hour,
}

// Activity event kinds, in the order events of one moment are listed.
const (
	activityNew      = "new"
	activityUrgent   = "urgent"
	activityReopened = "reopened"
	activityResolved = "resolved"
)

var activityOrder = map[string]int{activityNew: 0, activityUrgent: 1,
	activityReopened: 2, activityResolved: 3}

// ActivityResponse is the /api/activity response: what changed in the
// window, newest first, at most ?limit= events (maxActivity unless
// asked). Total counts every event listed in the window, so the page
// can say more happened; Kinds counts them by kind, so its summary
// line covers the whole window, not only the events it shows.
// Changes nobody was told about (an issue that settled before alerting,
// its resolve) are left out unless ?untold=1 asks for them; Untold
// counts them either way, so the page can offer to show them.
type ActivityResponse struct {
	Since  string          `json:"since"`
	Events []ActivityEvent `json:"events"`
	Total  int             `json:"total"`
	Kinds  map[string]int  `json:"kinds"`
	Untold int             `json:"untold"`
	// WithUntold says the events include the untold ones (?untold=1).
	WithUntold bool `json:"withUntold"`
	// NotWatching are the times in the window kwatch was not running,
	// cut to it, oldest first: a jump in time there is not silence.
	NotWatching []health.NotWatchingSpan `json:"notWatching,omitempty"`
	// Alerts are Alertmanager alerts that found no workload in the
	// window: no incident to link (alerts.go).
	Alerts []AlertActivity `json:"alerts,omitempty"`
}

// ActivityEvent is one change to one incident: it opened (new), became
// more urgent (its tier rose), came back (reopened or recurred) or
// resolved.
// The other fields are the incident as it is now.
type ActivityEvent struct {
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Severity  string    `json:"severity"`
	State     string    `json:"state"`
	Namespace string    `json:"namespace"`
	Workload  string    `json:"workload"`
	// WorkloadKind is the root object's kind, as the list shows it.
	WorkloadKind string `json:"workloadKind,omitempty"`
	// Untold marks a change no message reached (told_counts.go).
	Untold bool `json:"untold,omitempty"`
	// Lasted is how many seconds the issue went on, on a resolve.
	Lasted int64 `json:"lasted,omitempty"`
	// root and own find the copies of one event: a recurrence carries
	// the opens and resolves of the incident it repeats. own marks the
	// copy of the incident the event happened to.
	root string
	own  bool
}

// activityHandler serves GET
// /api/activity?since=1h|24h|7d&untold=1&limit=N, with an ETag like the
// list.
func (s *Server) activityHandler(w http.ResponseWriter, r *http.Request) {
	if !onlyGet(w, r) {
		return
	}
	q := r.URL.Query()
	since := q.Get("since")
	window, ok := activityWindows[since]
	if !ok || len(q["since"]) > 1 {
		writeBadQuery(w, badQuery("since", since,
			"Unknown activity window: %q. Use 1h, 24h or 7d.", since))
		return
	}
	untold := q.Get("untold")
	if (untold != "" && untold != "0" && untold != "1") ||
		len(q["untold"]) > 1 {
		writeBadQuery(w, badQuery("untold", untold,
			"Unknown untold value: %q. Use 1 or 0.", untold))
		return
	}
	limit, ok := activityLimit(q["limit"])
	if !ok {
		raw := q.Get("limit")
		writeBadQuery(w, badQuery("limit", raw,
			"Unknown limit: %q. Use a number from 1 to 200.", raw))
		return
	}
	v := s.view()
	if v == nil {
		unavailable(w)
		return
	}
	markRevision(w, v)
	out := buildActivity(v.Incidents(), s.now.Now(), window,
		s.texts.redact, untold == "1").newest(limit)
	out.Since = cmp.Or(since, "1h")
	now := s.now.Now()
	out.NotWatching = spansWithin(s.notWatching(), now.Add(-window), now)
	out.Alerts = s.alertActivity(window)
	writeTagged(w, r, out)
}

// buildActivity lists the events of items within window before now,
// newest first; ties fall back to the incident ID and the kind, so two
// reads of the same incidents give the same body. Quiet incidents are
// left out, as on the active list, and so are the changes nobody was
// told about unless withUntold.
func buildActivity(items []incident.Incident, now time.Time,
	window time.Duration, red func(string) string,
	withUntold bool) ActivityResponse {
	from := now.Add(-window)
	in := func(t time.Time) bool {
		return !t.IsZero() && t.After(from) && !t.After(now)
	}
	events := make([]ActivityEvent, 0)
	for i, p := range items {
		if i >= maxSimilarScan {
			break
		}
		if p.Tier == incident.Silent {
			continue
		}
		events = appendActivity(events, p, in, red)
	}
	events = dropCopies(events)
	untold := 0
	for _, e := range events {
		if e.Untold {
			untold++
		}
	}
	if !withUntold {
		events = slices.DeleteFunc(events, func(e ActivityEvent) bool {
			return e.Untold
		})
	}
	slices.SortFunc(events, func(a, b ActivityEvent) int {
		return cmp.Or(b.At.Compare(a.At), cmp.Compare(a.ID, b.ID),
			cmp.Compare(activityOrder[a.Kind], activityOrder[b.Kind]))
	})
	kinds := map[string]int{}
	for _, e := range events {
		kinds[e.Kind]++
	}
	return ActivityResponse{Events: events, Total: len(events),
		Kinds: kinds, Untold: untold, WithUntold: withUntold}
}

// newest keeps the first n events, the newest.
func (r ActivityResponse) newest(n int) ActivityResponse {
	r.Events = r.Events[:min(len(r.Events), n)]
	return r
}

// activityLimit reads ?limit=: maxActivity when absent, else a number
// from 1 to maxActivityLimit, given once.
func activityLimit(vals []string) (int, bool) {
	if len(vals) == 0 {
		return maxActivity, true
	}
	n, err := strconv.Atoi(vals[0])
	if len(vals) > 1 || err != nil || n < 1 || n > maxActivityLimit {
		return 0, false
	}
	return n, true
}

// appendActivity adds p's events that in keeps.
func appendActivity(events []ActivityEvent, p incident.Incident,
	in func(time.Time) bool, red func(string) string) []ActivityEvent {
	var item *IncidentListItem
	add := func(at time.Time, kind string, own, told bool,
		opened time.Time) {
		if !in(at) {
			return
		}
		if item == nil {
			v := listItem(p, red)
			item = &v
		}
		events = append(events, ActivityEvent{At: at, Kind: kind,
			ID: item.ID, Title: item.Title, Severity: item.Severity,
			State: item.State, Namespace: item.Namespace,
			Workload: item.Workload, WorkloadKind: item.WorkloadKind,
			Untold: !told, Lasted: lasted(kind, opened, at),
			root: p.Root.String(), own: own})
	}
	// An opening was told when a message of it went out (openingTold);
	// a tier rise or a resolve of the current incident when the incident
	// was; an earlier occurrence's resolve when that occurrence was heard.
	told := !p.Untold()
	for i, at := range openings(p) {
		add(at, openingKind(p, i, at), !at.Before(p.Opened),
			openingTold(p, at), time.Time{})
	}
	for _, at := range urgentTimes(p) {
		add(at, activityUrgent, !at.Before(p.Opened), told, time.Time{})
	}
	for _, o := range p.History {
		if !o.Split {
			add(o.Resolved, activityResolved, false, o.Heard, o.Opened)
		}
	}
	// A superseded or split incident closes because others took its
	// failures over: nothing was fixed.
	if !closedElsewhere(p) {
		add(p.Resolved, activityResolved, true, told, p.Opened)
	}
	return events
}

// lasted is how many seconds a resolved issue went on, else 0.
func lasted(kind string, opened, at time.Time) int64 {
	if kind != activityResolved || opened.IsZero() || !at.After(opened) {
		return 0
	}
	return int64(at.Sub(opened).Seconds())
}

// urgentTimes are when p became more urgent: every tier rise its
// journal recorded and, before the journal's first entry (an incident
// saved by an older kwatch), every "paging again" in its timeline.
func urgentTimes(p incident.Incident) []time.Time {
	var out []time.Time
	var since time.Time
	for i, t := range p.Journal.Transitions {
		if i == 0 {
			since = t.At
		}
		if t.Kind == incident.TransitionTierRaised {
			out = append(out, t.At)
		}
	}
	for _, e := range p.Timeline {
		if !since.IsZero() && !e.At.Before(since) {
			continue
		}
		if kind, _ := classifyEvent(e.Text); kind == kindPagedAgain {
			out = append(out, e.At)
		}
	}
	return out
}

// dropCopies keeps one event per moment, root and change: the copy of
// the incident it happened to, else the first by ID.
func dropCopies(events []ActivityEvent) []ActivityEvent {
	// A new and a reopened copy are the same opening.
	class := func(e ActivityEvent) string {
		if e.Kind == activityReopened {
			return activityNew
		}
		return e.Kind
	}
	slices.SortFunc(events, func(a, b ActivityEvent) int {
		return cmp.Or(a.At.Compare(b.At), cmp.Compare(a.root, b.root),
			strings.Compare(class(a), class(b)), boolFirst(a.own, b.own),
			cmp.Compare(activityOrder[a.Kind], activityOrder[b.Kind]),
			cmp.Compare(a.ID, b.ID))
	})
	return slices.CompactFunc(events, func(a, b ActivityEvent) bool {
		return a.At.Equal(b.At) && a.root == b.root && class(a) == class(b)
	})
}

// boolFirst orders true before false.
func boolFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
}

// openingKind is "new" for the first time an incident opened and
// "reopened" for every later time, a recurrence of an earlier incident
// included. The earliest opening kept is the first unless an earlier
// occurrence is remembered.
func openingKind(p incident.Incident, i int, at time.Time) string {
	if i == 0 && p.Previous == "" &&
		(len(p.History) == 0 || !p.History[0].Opened.Before(at)) {
		return activityNew
	}
	return activityReopened
}
