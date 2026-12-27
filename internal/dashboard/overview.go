package dashboard

import (
	"cmp"
	"net/http"
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// overviewTop bounds the issues "Look at these first" lists.
const overviewTop = 8

// OverviewResponse is the /api/overview response: the Overview's top
// in one read. Counts are the issues not resolved by severity;
// LookFirst the issues to open first; FailedSendsLastHour the provider
// sends that failed or are retried in the last hour, absent without
// delivery (as failedLastHour on /api/status).
type OverviewResponse struct {
	Counts              SeverityCounts  `json:"counts"`
	LookFirst           []OverviewIssue `json:"lookFirst"`
	FailedSendsLastHour *int            `json:"failedSendsLastHour,omitempty"`
	// Releases is the last 24 hours of releases; absent until the
	// release book is read.
	Releases *ReleaseSummary `json:"releases,omitempty"`
	// Insights and Trends are the "This week" part of the Overview,
	// computed for the time zone of the request (tz).
	Insights *InsightsResponse `json:"insights,omitempty"`
	Trends   *TrendsResponse   `json:"trends,omitempty"`
	// Namespaces is how many namespaces the counted issues are in, and
	// Namespace the one when it is one; 0 when any is cluster-wide.
	Namespaces int    `json:"namespaces,omitempty"`
	Namespace  string `json:"namespace,omitempty"`
	// ScalingHold is set while pages are held because the cluster is
	// scaling.
	ScalingHold *ScalingHold `json:"scalingHold,omitempty"`
	// OldProblems counts the old problems that opened no issue
	// (old_problems.go); absent when the reader cannot say.
	OldProblems *OldProblems `json:"oldProblems,omitempty"`
}

// SeverityCounts count issues by severity in the page's words: urgent
// (page), attention (notify), low (digest) and quiet (silent).
type SeverityCounts struct {
	Urgent    int `json:"urgent"`
	Attention int `json:"attention"`
	Low       int `json:"low"`
	Quiet     int `json:"quiet"`
}

// add counts one issue at tier.
func (c *SeverityCounts) add(t incident.Tier) {
	switch t {
	case incident.Page:
		c.Urgent++
	case incident.Notify:
		c.Attention++
	case incident.Digest:
		c.Low++
	default:
		c.Quiet++
	}
}

// OverviewIssue is one issue to look at: Kind and Name are its root
// object's, Since when it started, Acked whether someone acknowledged
// it.
type OverviewIssue struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Namespace string    `json:"namespace,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Name      string    `json:"name,omitempty"`
	Severity  string    `json:"severity"`
	State     string    `json:"state"`
	Since     time.Time `json:"since"`
	Acked     bool      `json:"acked,omitempty"`
	// Why is the short why a list row shows (IncidentListItem.Why).
	Why string `json:"why,omitempty"`
	// Line and LogLine are the row's second line, as in the list.
	Line    string `json:"line,omitempty"`
	LogLine string `json:"logLine,omitempty"`
}

// overviewHandler serves GET /api/overview.
func (s *Server) overviewHandler(w http.ResponseWriter, r *http.Request) {
	if !onlyGet(w, r) {
		return
	}
	v := s.view()
	if v == nil {
		unavailable(w)
		return
	}
	zone, err := parseZone(r.URL.Query())
	if err != nil {
		writeBadQuery(w, err)
		return
	}
	markRevision(w, v)
	all := v.Incidents()
	items := all
	if len(items) > maxInsightScan {
		items = items[:maxInsightScan]
	}
	out := buildOverview(items, s.texts.redact)
	s.addLookWhys(v, out.LookFirst)
	proven := s.proof()
	insights := s.insights(items, zone, proven)
	trends := buildTrends(all, s.now.Now(), zone,
		incident.DefaultRemember, proven)
	out.Insights, out.Trends = &insights, &trends
	out.FailedSendsLastHour = s.failedLastHour()
	out.ScalingHold = s.scalingHold(s.now.Now())
	out.OldProblems = s.oldProblems(v, s.now.Now())
	if snap, ok := s.releaseBookSnapshot(); ok {
		out.Releases = summarizeReleases(snap,
			s.now.Now().Add(-releaseWindow))
		linkReleaseIssues(out.Releases, all, s.texts.redact)
	}
	writeTagged(w, r, out)
}

// buildOverview counts the issues not resolved and picks the ones to
// look at first.
func buildOverview(
	items []incident.Incident, red func(string) string,
) OverviewResponse {
	if red == nil {
		red = func(s string) string { return s }
	}
	out := OverviewResponse{LookFirst: make([]OverviewIssue, 0)}
	var live []incident.Incident
	for _, p := range items {
		if p.State == incident.Resolved {
			continue
		}
		out.Counts.add(p.Tier)
		if activeIssue(p) {
			live = append(live, p)
		}
	}
	out.Namespaces, out.Namespace = spanOf(items)
	slices.SortFunc(live, lookFirst)
	for _, p := range live[:min(len(live), overviewTop)] {
		out.LookFirst = append(out.LookFirst, overviewIssue(p, red))
	}
	return out
}

// spanOf is where the unresolved issues above Quiet are: how many
// namespaces, and its name when there is one. Zero when one of them
// belongs to no namespace.
func spanOf(items []incident.Incident) (int, string) {
	seen := map[string]bool{}
	for _, p := range items {
		if p.State == incident.Resolved || p.Tier == incident.Silent {
			continue
		}
		if p.Root.Namespace == "" {
			return 0, ""
		}
		seen[p.Root.Namespace] = true
	}
	for name := range seen {
		if len(seen) == 1 {
			return 1, name
		}
	}
	return len(seen), ""
}

// lookFirst orders the most urgent issues first (an urgent one nobody
// acknowledged, then an acknowledged urgent one, then needs attention,
// then low), and within a level the one going on longest.
func lookFirst(a, b incident.Incident) int {
	return cmp.Or(cmp.Compare(rankOf(a), rankOf(b)),
		a.Opened.Compare(b.Opened), cmp.Compare(a.ID, b.ID))
}

func rankOf(p incident.Incident) int {
	switch {
	case p.Tier == incident.Page && p.Ack == nil:
		return 0
	case p.Tier == incident.Page:
		return 1
	case p.Tier == incident.Notify:
		return 2
	}
	return 3
}

func overviewIssue(
	p incident.Incident, red func(string) string,
) OverviewIssue {
	title, _ := shortText(titleFor(p, red), maxInsightText)
	return OverviewIssue{ID: p.ID, Title: title,
		Namespace: p.Root.Namespace, Kind: string(p.Root.Kind),
		Name: p.Root.Name, Severity: p.Tier.String(),
		State: p.State.String(), Since: p.Opened, Acked: p.Ack != nil}
}
