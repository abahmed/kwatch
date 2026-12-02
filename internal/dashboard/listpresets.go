package dashboard

import (
	"net/url"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// presetToday is the id of the "New today" quick view: its start of
// day comes from ?todayStart=, the reader's midnight.
const presetToday = "today"

// listPreset is one quick view of the Issues page (web/js/listquery.js
// PRESETS) as a list query, so its count goes through the same filter
// as the list a click on it shows.
type listPreset struct {
	id    string
	query url.Values
}

// listPresets are the quick views, in the order the page suggests
// them.
var listPresets = []listPreset{
	{"unacked", url.Values{"severity": {"page", "notify"},
		"acked": {"false"}}},
	{presetToday, url.Values{}},
	{"long", url.Values{"startedBefore": {"24h"}}},
	{"cleanup", url.Values{"bucket": {bucketCleanup}}},
	{"resolved", url.Values{"status": {stateResolved},
		"since": {"24h"}}},
	{"ongoing", url.Values{"bucket": {bucketOngoing}}},
	{"stopped", url.Values{"status": {stateResolved},
		"stopped": {"true"}}},
}

// presetFilter is a quick view's parsed filter.
type presetFilter struct {
	id     string
	filter filter
}

// parsePresets reads ?presetCounts= (true asks for the count of each
// quick view) and ?todayStart=, how long ago the reader's day began as
// a Go duration (midnight UTC without it). It is nil unless asked.
func parsePresets(q url.Values, now time.Time) ([]presetFilter, error) {
	switch raw := q.Get("presetCounts"); raw {
	case "", "false":
		return nil, nil
	case "true":
	default:
		return nil, badQuery("presetCounts", raw,
			"presetCounts must be true or false, not %q.", raw)
	}
	today, err := parseAgo("todayStart", q.Get("todayStart"), now)
	if err != nil {
		return nil, err
	}
	if today.IsZero() {
		y, m, d := now.UTC().Date()
		today = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	out := make([]presetFilter, 0, len(listPresets))
	for _, p := range listPresets {
		f, err := parseFilter(p.query, now)
		if err != nil {
			return nil, err
		}
		if p.id == presetToday {
			f.startedAfter = today
		}
		out = append(out, presetFilter{id: p.id, filter: f})
	}
	return out, nil
}

// newPresetCounts is every quick view at 0; nil when none was asked.
func newPresetCounts(presets []presetFilter) map[string]int {
	if presets == nil {
		return nil
	}
	out := make(map[string]int, len(presets))
	for _, p := range presets {
		out[p.id] = 0
	}
	return out
}

// countPresets adds p to the count of each quick view whose list
// holds it.
func countPresets(counts map[string]int, presets []presetFilter,
	p incident.Incident, item IncidentListItem, bucket string) {
	for _, pf := range presets {
		if pf.filter.holds(p, item, bucket) {
			counts[pf.id]++
		}
	}
}

// holds reports whether the list f describes holds p (its row item, in
// bucket): it passes every filter, as buildList's matched rows do.
func (f filter) holds(p incident.Incident, item IncidentListItem,
	bucket string) bool {
	return f.passes(item) == passAll&^passBucket &&
		(f.bucket == "" || f.bucket == bucket) && f.restOK(p, item)
}
