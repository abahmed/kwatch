package dashboard

import (
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/alertmanager"
	"github.com/abahmed/kwatch/internal/incident"
)

// maxAlertRows bounds the alerts the detail lists.
const maxAlertRows = 20

// AlertSource is what the Alertmanager receiver tells the dashboard.
type AlertSource interface {
	Status() alertmanager.Status
	Activity() []alertmanager.Activity
}

type alertSource struct{ AlertSource }

// SetAlerts sets the Alertmanager receiver's state; nil means the
// receiver is not running.
func (s *Server) SetAlerts(src AlertSource) {
	if src == nil {
		s.sources.alerts.Store(nil)
		return
	}
	v := alertSource{src}
	s.sources.alerts.Store(&v)
}

func (s *Server) alerts() AlertSource {
	if a := s.sources.alerts.Load(); a != nil {
		return a.AlertSource
	}
	return nil
}

// alertmanagerStatus is /api/status's alertmanager field.
func (s *Server) alertmanagerStatus() alertmanager.Status {
	if a := s.alerts(); a != nil {
		return a.Status()
	}
	return alertmanager.Status{}
}

// AlertDetail is one alert on an incident's detail.
type AlertDetail struct {
	Fingerprint   string    `json:"fingerprint"`
	Alertname     string    `json:"alertname"`
	Severity      string    `json:"severity,omitempty"`
	Status        string    `json:"status"`
	StartsAt      time.Time `json:"startsAt,omitzero"`
	EndsAt        time.Time `json:"endsAt,omitzero"`
	Summary       string    `json:"summary,omitempty"`
	GeneratorHost string    `json:"generatorHost,omitempty"`
	// More counts the alerts left out past the first maxAlertRows;
	// set on the last row only.
}

// alertDetails lists the alerts of p by start time, at most
// maxAlertRows.
func alertDetails(p incident.Incident, red func(string) string) []AlertDetail {
	alerts := slices.Clone(p.Alerts)
	slices.SortStableFunc(alerts, func(a, b incident.AlertEvidence) int {
		return a.StartsAt.Compare(b.StartsAt)
	})
	if len(alerts) > maxAlertRows {
		alerts = alerts[:maxAlertRows]
	}
	out := make([]AlertDetail, 0, len(alerts))
	for _, a := range alerts {
		out = append(out, AlertDetail{Fingerprint: a.Fingerprint,
			Alertname: a.Alertname, Severity: a.Severity, Status: a.Status,
			StartsAt: a.StartsAt, EndsAt: a.EndsAt,
			Summary: red(a.Summary), GeneratorHost: a.GeneratorHost})
	}
	return out
}

// AlertActivity is an Alertmanager alert that found no workload, for
// the Activity page. It has no incident to link.
type AlertActivity struct {
	At        time.Time `json:"at"`
	Kind      string    `json:"kind"`
	Alertname string    `json:"alertname"`
	Reason    string    `json:"reason"`
}

func (s *Server) alertActivity(window time.Duration) []AlertActivity {
	a := s.alerts()
	if a == nil {
		return nil
	}
	from := s.now.Now().Add(-window)
	var out []AlertActivity
	for _, e := range a.Activity() {
		if e.At.After(from) {
			out = append(out, AlertActivity{At: e.At,
				Kind: alertmanager.ActivityKind, Alertname: e.Alertname,
				Reason: e.Reason})
		}
	}
	return out
}

// takeSources removes ?source= from q and returns its values. A value
// other than detected, alertmanager or both is a bad query.
func takeSources(q url.Values) ([]string, bool) {
	raw := q["source"]
	q.Del("source")
	var out []string
	for _, v := range raw {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if !slices.Contains([]string{incident.SourceDetected,
				incident.SourceAlertmanager, incident.SourceBoth},
				part) {
				return nil, false
			}
			out = append(out, part)
		}
	}
	return out, true
}

// sourceFacet counts the incidents by source.
func sourceFacet(items []incident.Incident) map[string]int {
	out := map[string]int{incident.SourceDetected: 0,
		incident.SourceAlertmanager: 0, incident.SourceBoth: 0}
	for _, p := range items {
		out[p.Source()]++
	}
	return out
}

func filterSource(
	items []incident.Incident, want []string,
) []incident.Incident {
	if len(want) == 0 {
		return items
	}
	out := make([]incident.Incident, 0, len(items))
	for _, p := range items {
		if slices.Contains(want, p.Source()) {
			out = append(out, p)
		}
	}
	return out
}
