package dashboard

import "time"

// Timing is how fast kwatch saw and told: StartedAt is when the first
// failure began (as Kubernetes reported it), NoticedAt when kwatch
// first opened the issue (before any time it came back), ToldAt when a
// channel first accepted a message about the issue (its first opening
// included, when it came back) and
// ToldVia that channel, LastToldAt when one last did and LastToldVia
// that channel: the page says "told at" for the first and "last
// update" for the last. Each is omitted when unknown.
type Timing struct {
	StartedAt   time.Time `json:"startedAt,omitzero"`
	NoticedAt   time.Time `json:"noticedAt,omitzero"`
	ToldAt      time.Time `json:"toldAt,omitzero"`
	ToldVia     string    `json:"toldVia,omitempty"`
	LastToldAt  time.Time `json:"lastToldAt,omitzero"`
	LastToldVia string    `json:"lastToldVia,omitempty"`
}

// SameTimeItem is another issue that started within a few minutes of
// this one. Relation is "same node", "same namespace" or "cluster".
type SameTimeItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Severity  string    `json:"severity"`
	State     string    `json:"state"`
	Namespace string    `json:"namespace,omitempty"`
	StartedAt time.Time `json:"startedAt"`
	Relation  string    `json:"relation"`
	// GapSeconds is how many seconds apart the two started, when that
	// is under a minute: "started 4 s apart".
	GapSeconds int `json:"gapSeconds,omitempty"`
}

// UsageHistory is one container's hourly peaks of one resource over
// the last 24 hours, oldest first. Metric is "memory" (bytes) or "cpu"
// (millicores); Limit is the container's limit in the same unit, 0
// when it has none.
type UsageHistory struct {
	Namespace string      `json:"namespace"`
	Pod       string      `json:"pod"`
	Container string      `json:"container"`
	Metric    string      `json:"metric"`
	Limit     int64       `json:"limit,omitempty"`
	Peaks     []UsagePeak `json:"peaks"`
}

// UsagePeak is the highest reading of one clock hour.
type UsagePeak struct {
	Start time.Time `json:"start"`
	Value int64     `json:"value"`
}
