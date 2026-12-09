package dashboard

// ListResponse is the /api/incidents response: one page of the
// filtered, sorted list.
//
// Total is how many incidents match every filter and TotalPages how
// many pages of PageSize they fill; Page and PageSize echo the page
// asked for. A page past the last is empty. Facets count the filtered
// set by severity, state, namespace, kind, acknowledgement and
// stopped watching, each ignoring its own filter, so a choice shows
// what picking it would show. ModeLabels name each failure type of the
// request's ?mode= in plain words, as the Overview's causes card does.
// PresetCounts, only when the request has ?presetCounts=true, is how
// many issues each quick view of the Issues page (listpresets.go)
// would show, whatever the request's own filters.
type ListResponse struct {
	Incidents  []IncidentListItem `json:"incidents"`
	Total      int                `json:"total"`
	Page       int                `json:"page"`
	PageSize   int                `json:"pageSize"`
	TotalPages int                `json:"totalPages"`
	Facets     ListFacets         `json:"facets"`
	ModeLabels map[string]string  `json:"modeLabels,omitempty"`
	// PresetCounts is optional: older servers never send it.
	PresetCounts map[string]int `json:"presetCounts,omitempty"`
}

// ListFacets are the counts behind the filter chips and pickers, each
// a value and how many issues have it. State ignores status as well,
// so it counts the active and the resolved issues. Namespace and Kind
// hold the 50 and 20 with the most issues; Acked counts acknowledged
// ("true") and not acknowledged ("false") issues, and Stopped the
// resolved issues kwatch stopped watching at their still-broken cap
// ("true") and the others ("false").
type ListFacets struct {
	Severity  map[string]int `json:"severity"`
	State     map[string]int `json:"state"`
	Namespace map[string]int `json:"namespace"`
	Kind      map[string]int `json:"kind"`
	Acked     map[string]int `json:"acked"`
	Stopped   map[string]int `json:"stopped"`
	// Bucket counts the active issues of each part of the active list
	// (?bucket=, buckets.go): attention, ongoing and cleanup.
	Bucket map[string]int `json:"bucket"`
	// Source counts the issues by who found them: detected,
	// alertmanager or both.
	Source map[string]int `json:"source"`
}
