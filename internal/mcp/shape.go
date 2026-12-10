package mcp

import (
	"encoding/json"
	"time"
)

// listItem is the part of a dashboard list row a client needs, under
// the dashboard's own field names.
type listItem struct {
	ID           string    `json:"id"`
	State        string    `json:"state"`
	Severity     string    `json:"severity"`
	Summary      string    `json:"summary"`
	Namespace    string    `json:"namespace"`
	Workload     string    `json:"workload"`
	WorkloadKind string    `json:"workloadKind,omitempty"`
	FirstSeen    time.Time `json:"firstSeen"`
	LastSeen     time.Time `json:"lastSeen"`
	ResolvedAt   time.Time `json:"resolvedAt,omitzero"`
	RootCause    string    `json:"rootCause,omitempty"`
	RepeatCount  int       `json:"repeatCount"`
}

type apiItem struct {
	listItem
	Title string `json:"title"`
}

// shapeList trims a dashboard list to limit rows, newest first, with
// the total and whether rows were left out.
func shapeList(body []byte, limit int) (string, bool) {
	var in struct {
		Total     int       `json:"total"`
		Incidents []apiItem `json:"incidents"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return "kwatch returned an unreadable list.", true
	}
	items := make([]listItem, 0, min(limit, len(in.Incidents)))
	for _, it := range in.Incidents {
		if len(items) == limit {
			break
		}
		it.Summary = it.Title
		items = append(items, it.listItem)
	}
	return encode(map[string]any{"total": in.Total,
		"truncated": in.Total > len(items), "incidents": items})
}

// shapeStatus keeps the status fields a client reads.
func shapeStatus(body []byte) (string, bool) {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(body, &in); err != nil {
		return "kwatch returned an unreadable status.", true
	}
	out := map[string]json.RawMessage{}
	for _, k := range []string{"version", "edition", "cluster",
		"lastScan", "lastScanLate", "watchedNamespaces",
		"excludedNamespaces", "failedLastHour", "perChannelHealth"} {
		if v, ok := in[k]; ok {
			out[k] = v
		}
	}
	return encode(out)
}

func encode(v any) (string, bool) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "kwatch could not write the answer.", true
	}
	return string(b), false
}
