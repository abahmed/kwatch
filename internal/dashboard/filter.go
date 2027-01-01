package dashboard

import (
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/redact"
)

// maxQueryLength bounds the search text, maxSearchTerms the number of
// q and exclude terms together (each one is looked for in every
// incident), maxLikeLength the incident ID of ?like= and maxModes the
// failure types of ?mode=.
const (
	maxQueryLength = 200
	maxSearchTerms = 10
	maxLikeLength  = 128
	maxModes       = 20
	// maxFilterValues bounds each repeatable filter (namespace, kind,
	// node, mode): every value is looked up for every incident.
	maxFilterValues = 50
)

// List states: an incident is active until it resolves.
const (
	stateActive   = "active"
	stateResolved = "resolved"
	stateSettling = "settling"
)

var (
	knownSeverities = []string{"page", "notify", "digest", "silent"}
	// activeStates are the states of an active issue.
	activeStates = []string{"settling", "open", "recovering", "flapping"}
	knownStates  = append(slices.Clone(activeStates), stateResolved)
	ackedValues  = []string{"true", "false"}
)

// filter is the /api/incidents query. status picks the list; the rest
// narrow it. Every repeatable value is OR-ed, different keys are AND-ed,
// except q, where every value must match, and exclude, where none may.
type filter struct {
	// status is active, resolved or "" for both.
	status     string
	namespaces map[string]bool
	// workloads are root names (?workload=), repeatable and OR-ed; not a
	// facet, so it narrows the list and its counts alike.
	workloads map[string]bool
	// kinds are lower-case root kinds: deployment, node.
	kinds map[string]bool
	// texts and excludes are lower-case search terms.
	texts      []string
	excludes   []string
	severities map[string]bool
	states     map[string]bool
	since      time.Time
	// startedAfter and startedBefore bound when an incident was first
	// seen, for "new today" and "going on over a day".
	startedAfter  time.Time
	startedBefore time.Time
	// red redacts text the search reads; nil is redact.Evidence.
	red func(string) string
	// acked narrows to acknowledged ("true") or not ("false") issues;
	// both, like none, keep every issue.
	acked map[string]bool
	// like is the incident ID of ?like=: only incidents with the same
	// error (similar.go). likeKey is that incident's key, set by
	// buildList; "" matches nothing.
	like    string
	likeKey string
	// nodes are node names (?node=): only incidents whose pods run on
	// one of them, or that are about one. onNodes is the IDs of those
	// incidents, set by the handler from the inventory.
	nodes   map[string]bool
	onNodes map[string]bool
	// wrongReleases is ?release=bad: only issues a release that went
	// wrong caused. onWrong is their IDs, set by the handler.
	wrongReleases bool
	onWrong       map[string]bool
	// modes are failure families (?mode=, insights_causes.go).
	modes map[string]bool
	// stopped narrows to resolved issues kwatch stopped watching at
	// their still-broken cap ("true") or not ("false").
	stopped map[string]bool
	// bucket is ?bucket= (buckets.go): one part of the active list, or
	// "" for all of it.
	bucket string
}

// parseFilter reads the query. status is active (the default), resolved
// or all. severity, state, namespace, kind (the root's kind, any case)
// and acked (true, false) are repeatable: the values of one are OR-ed.
// since, startedAfter and startedBefore are Go durations back from now
// ("24h"). q and exclude are repeatable search terms, at most
// maxSearchTerms of them and maxQueryLength characters together. like
// is one incident ID. stopped (true, false) is repeatable like acked.
// Every error is a queryError.
func parseFilter(q url.Values, now time.Time) (filter, error) {
	q = stateAsStatus(q)
	for _, key := range []string{"namespace", "kind", "workload"} {
		if err := capValues(q, key); err != nil {
			return filter{}, err
		}
	}
	f := filter{namespaces: anySet(q["namespace"]),
		workloads: anySet(q["workload"]),
		kinds:     anySet(lowerTerms(q["kind"])),
		texts:     lowerTerms(q["q"]),
		excludes:  lowerTerms(q["exclude"])}
	err := parseSearch(q, &f)
	if err != nil {
		return f, err
	}
	if f.nodes, f.modes, err = parseNodesModes(q); err != nil {
		return f, err
	}
	if f.status, err = parseStatus(q.Get("status")); err != nil {
		return f, err
	}
	if f.bucket, err = parseBucket(q); err != nil {
		return f, err
	}
	sets := []struct {
		key   string
		known []string
		into  *map[string]bool
	}{
		{"state", knownStates, &f.states},
		{"acked", ackedValues, &f.acked},
		{"stopped", ackedValues, &f.stopped},
		{"severity", knownSeverities, &f.severities},
	}
	for _, s := range sets {
		if *s.into, err = parseSet(s.key, q[s.key], s.known); err != nil {
			return f, err
		}
	}
	return parseTimes(q, now, f)
}

// parseSearch reads the search terms and like into f.
func parseSearch(q url.Values, f *filter) error {
	words := append(slices.Clone(f.texts), f.excludes...)
	if len(words) > maxSearchTerms {
		return badQuery("q", words[maxSearchTerms],
			"Too many search words: %d is the limit.", maxSearchTerms)
	}
	if termsLength(words) > maxQueryLength {
		return badQuery("q", "",
			"The search is too long: %d characters is the limit.",
			maxQueryLength)
	}
	if len(q["like"]) > 1 || len(q.Get("like")) > maxLikeLength {
		return badQuery("like", q.Get("like"),
			"The similar issues link names no issue.")
	}
	f.like = q.Get("like")
	if v := q["release"]; len(v) > 1 || (len(v) == 1 && v[0] != "bad") {
		return badQuery("release", q.Get("release"),
			"Unknown release filter: use release=bad.")
	}
	f.wrongReleases = q.Get("release") == "bad"
	return nil
}

// capValues refuses a repeatable filter given more than
// maxFilterValues times.
func capValues(q url.Values, key string) error {
	if len(q[key]) > maxFilterValues {
		return badQuery(key, "",
			"Too many %s values: %d is the limit.", key, maxFilterValues)
	}
	return nil
}

// maxNodeName bounds a ?node= value: a Kubernetes object name.
const maxNodeName = 253

// parseNodesModes reads the repeatable node and mode filters.
func parseNodesModes(q url.Values) (nodes, modes map[string]bool,
	err error) {
	for _, key := range []string{"node", "mode"} {
		if err = capValues(q, key); err != nil {
			return nil, nil, err
		}
	}
	for _, n := range q["node"] {
		if n == "" || len(n) > maxNodeName {
			return nil, nil, badQuery("node", n,
				"Not a node name: %q.", n)
		}
	}
	for _, m := range q["mode"] {
		if !validMode(m) {
			return nil, nil, badQuery("mode", m,
				"Unknown failure type: %s.", m)
		}
	}
	modes = anySet(q["mode"])
	if len(modes) > maxModes {
		return nil, nil, badQuery("mode", "",
			"Too many failure types: %d is the limit.", maxModes)
	}
	return anySet(q["node"]), modes, nil
}

// parseStatus reads status: active (the default), resolved or all.
func parseStatus(raw string) (string, error) {
	switch raw {
	case "", stateActive:
		return stateActive, nil
	case stateResolved:
		return raw, nil
	case "all":
		return "", nil
	}
	return "", badQuery("status", raw,
		"Unknown status: %s. Use active, resolved or all.", raw)
}

// parseSet reads the repeated values of key, each one of known; nil
// when there are none.
func parseSet(key string, values, known []string) (map[string]bool,
	error) {
	var out map[string]bool
	for _, v := range values {
		if !slices.Contains(known, v) {
			return nil, badQuery(key, v, "Unknown %s: %q. Use %s.",
				key, v, strings.Join(known, ", "))
		}
		if out == nil {
			out = map[string]bool{}
		}
		out[v] = true
	}
	return out, nil
}

// anySet is values as a set; nil when there are none.
func anySet(values []string) map[string]bool {
	var out map[string]bool
	for _, v := range values {
		if out == nil {
			out = map[string]bool{}
		}
		out[v] = true
	}
	return out
}

// lowerTerms trims and lower-cases search terms, dropping empty ones.
func lowerTerms(values []string) []string {
	var out []string
	for _, v := range values {
		if v = strings.ToLower(strings.TrimSpace(v)); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func termsLength(terms []string) int {
	n := 0
	for _, t := range terms {
		n += len(t)
	}
	return n
}

// statusOK reports whether item is in the requested list (active,
// resolved or both) and in one of the narrowed states.
func (f filter) statusOK(item IncidentListItem) bool {
	resolved := item.State == stateResolved
	if (f.status == stateActive && resolved) ||
		(f.status == stateResolved && !resolved) {
		return false
	}
	return f.states == nil || f.states[item.State]
}

// severityOK applies the severity filter. Without one, quiet (silent)
// issues that are still active are left out (decision D4): kwatch
// tracks them but sends nothing.
func (f filter) severityOK(item IncidentListItem) bool {
	if f.severities != nil {
		return f.severities[item.Severity]
	}
	return item.Severity != "silent" || item.State == stateResolved
}

func (f filter) namespaceOK(item IncidentListItem) bool {
	return f.namespaces == nil || f.namespaces[item.Namespace]
}

// kindOK applies the kind filter: the root's kind, any case.
func (f filter) kindOK(item IncidentListItem) bool {
	return f.kinds == nil || f.kinds[strings.ToLower(item.WorkloadKind)]
}

func (f filter) ackedOK(item IncidentListItem) bool {
	return f.acked == nil || f.acked[strconv.FormatBool(item.AckedBy != "")]
}

func (f filter) stoppedOK(item IncidentListItem) bool {
	return f.stopped == nil ||
		f.stopped[strconv.FormatBool(item.StoppedTracking)]
}

// restOK applies the filters that are not facets: time, like and the
// search. since bounds resolved issues only: an active issue is going
// on now.
func (f filter) restOK(p incident.Incident, item IncidentListItem) bool {
	if !f.since.IsZero() && item.State == stateResolved &&
		item.ResolvedAt.Before(f.since) {
		return false
	}
	if !f.startedAfter.IsZero() &&
		item.FirstSeen.Before(f.startedAfter) {
		return false
	}
	if !f.startedBefore.IsZero() &&
		!item.FirstSeen.Before(f.startedBefore) {
		return false
	}
	if f.workloads != nil && !f.workloads[item.Workload] {
		return false
	}
	if f.modes != nil && !f.modes[modeFamily(p)] {
		return false
	}
	if f.nodes != nil && !f.onNodes[p.ID] {
		return false
	}
	if f.wrongReleases && !f.onWrong[p.ID] {
		return false
	}
	return f.likeOK(p) && f.matchesText(p, item)
}

// matchesText applies the search: every q term is found, no exclude
// term is.
func (f filter) matchesText(p incident.Incident, item IncidentListItem) bool {
	if len(f.texts) == 0 && len(f.excludes) == 0 {
		return true
	}
	red := f.red
	if red == nil {
		red = redact.Evidence
	}
	h := searchable(p, item, red)
	for _, t := range f.texts {
		if !h.contains(t) {
			return false
		}
	}
	for _, t := range f.excludes {
		if h.contains(t) {
			return false
		}
	}
	return true
}

// haystack is the lower-cased text a search looks in.
type haystack []string

func (h haystack) contains(needle string) bool {
	for _, s := range h {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

// searchable is what q looks in: the title, where it is, the ID and the
// cause sentence, lower-cased once per incident rather than per term.
func searchable(
	p incident.Incident, item IncidentListItem, red func(string) string,
) haystack {
	// The cause is searched as shown, redacted: matching the raw text
	// would let a search tell what a redacted secret contains.
	h := haystack{item.Title, item.Namespace, item.Workload, item.ID,
		item.Namespace + " / " + item.Workload,
		namedText(p, causeText(p), red)}
	for i, s := range h {
		h[i] = strings.ToLower(s)
	}
	return h
}
