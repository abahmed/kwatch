package dashboard

import (
	"net/url"
	"slices"
	"strconv"
	"time"
)

// List paging: the page sizes /api/incidents accepts, the default one,
// and the largest page number (far past any real list: kwatch keeps
// incidents a week).
var pageSizes = []int{25, 50, 100}

const (
	defaultPageSize = 50
	maxPage         = 100_000
)

// listRequest is a parsed /api/incidents query: the filter, the order
// and the page (1-based).
type listRequest struct {
	filter   filter
	sort     string
	desc     bool
	page     int
	pageSize int
	// why is the short why of an issue at a list fingerprint, for the
	// rows of the page only; nil leaves it out.
	why func(item *IncidentListItem)
	// presets are the quick views to count (?presetCounts=true);
	// nil counts none.
	presets []presetFilter
}

// parseListRequest reads the query. A value it doesn't know is an
// error with a plain message for a 400.
func parseListRequest(q url.Values, now time.Time) (listRequest, error) {
	f, err := parseFilter(q, now)
	if err != nil {
		return listRequest{}, err
	}
	req := listRequest{filter: f}
	if req.sort, req.desc, err = parseSort(q.Get("sort"),
		q.Get("dir")); err != nil {
		return req, err
	}
	if req.page, err = parsePage(q.Get("page")); err != nil {
		return req, err
	}
	if req.pageSize, err = parsePageSize(q.Get("pageSize")); err != nil {
		return req, err
	}
	req.presets, err = parsePresets(q, now)
	return req, err
}

// parseSort reads sort (a field of sortFields) and dir (asc or desc;
// empty is the field's own direction).
func parseSort(field, dir string) (string, bool, error) {
	spec, ok := sortFields[field]
	if field != "" && !ok {
		return "", false, badQuery("sort", field,
			"Unknown sort: %q.", field)
	}
	switch dir {
	case "":
		return field, spec.descends, nil
	case "asc", "desc":
		return field, dir == "desc", nil
	}
	return "", false, badQuery("dir", dir,
		"Unknown sort direction: %q. Use asc or desc.", dir)
}

// parsePage reads ?page=: empty is the first page.
func parsePage(raw string) (int, error) {
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxPage {
		return 0, badQuery("page", raw,
			"Page must be a number from 1 to %d, not %q.", maxPage, raw)
	}
	return n, nil
}

// parsePageSize reads ?pageSize=: empty is the default, anything but
// one of pageSizes is invalid.
func parsePageSize(raw string) (int, error) {
	if raw == "" {
		return defaultPageSize, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || !slices.Contains(pageSizes, n) {
		return 0, badQuery("pageSize", raw,
			"Page size must be 25, 50 or 100, not %q.", raw)
	}
	return n, nil
}
