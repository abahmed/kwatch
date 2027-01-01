package app

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/delivery"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/notification/compose"
	"github.com/abahmed/kwatch/internal/pipeline"
)

// dashboardDetail is what a sent decision leaves on its incident for the
// dashboard detail page: the composer's title, the runbook link and the
// captured output and evidence, all already redacted.
func dashboardDetail(
	d incident.Decision, m notification.Message, now time.Time,
) incident.Detail {
	out := incident.Detail{Headline: m.Title, DocsLink: runbookLink(m),
		Likely: likelyLine(m)}
	out.Facts = append(out.Facts, d.Facts.Output...)
	for _, f := range d.Facts.Evidence {
		out.Facts = append(out.Facts, f.Text)
	}
	out.Steps = pipeline.FixSteps(m, d.Incident)
	// A resolve keeps the account of what failed.
	if d.Action != incident.Resolve {
		out.Said = incident.Account{At: now,
			Lines: pipeline.Said(m, d.Incident)}
	}
	out.Evidence, out.Correlation = d.Facts.Report, d.Facts.Correlation
	return out
}

// runbookLink is the first runbook link among the message's steps.
func runbookLink(m notification.Message) string {
	for _, s := range m.Steps {
		rest, ok := strings.CutPrefix(s.Text, pipeline.RunbookStepPrefix)
		if !ok {
			continue
		}
		if _, url, ok := strings.Cut(rest, ": "); ok {
			return url
		}
	}
	return ""
}

// dashboardHealth reports each provider's delivery health to the
// dashboard.
func dashboardHealth(
	m *delivery.Manager,
) func() []dashboard.ChannelHealth {
	return func() []dashboard.ChannelHealth {
		out := make([]dashboard.ChannelHealth, 0)
		for _, h := range m.ProviderHealth() {
			out = append(out, dashboard.ChannelHealth{
				Channel:          h.Name,
				Type:             h.Name,
				LastSuccess:      h.LastSuccess,
				LastError:        h.LastError,
				LastErrorMessage: h.LastErrorMessage,
				Failing:          h.Reason != "",
				Since:            h.FailingSince,
				Problem:          delivery.PlainReason(h.Reason),
				Reason:           h.Reason,
				Waiting:          h.Waiting,
			})
		}
		return out
	}
}

// dashboardTrail reports what became of each incident's messages to the
// dashboard's incident page.
func dashboardTrail(
	m *delivery.Manager,
) func(id string) []dashboard.DeliveryAttempt {
	return func(id string) []dashboard.DeliveryAttempt {
		trail := m.SendTrail(id)
		out := make([]dashboard.DeliveryAttempt, 0, len(trail))
		for _, a := range trail {
			out = append(out, dashboard.DeliveryAttempt{
				At: a.At, Channel: a.Provider, Kind: a.Kind,
				Placement: a.Placement, Result: a.Result,
				Retries: a.Retries, Carrier: a.Carrier,
				Fallback: a.Fallback, Error: a.Error, Reason: a.Reason,
				Keyed: a.Keyed,
			})
		}
		return out
	}
}

// dashboardThreads names the incidents some channel keeps a thread of:
// a message of theirs was accepted.
func dashboardThreads(m *delivery.Manager) func() map[string]bool {
	return func() map[string]bool {
		out := map[string]bool{}
		for _, threads := range m.SnapshotThreads() {
			for key := range threads {
				out[key] = true
			}
		}
		return out
	}
}

// dashboardDeliveryDetail reports each incident's pager states and the
// texts its channels accepted to the dashboard's incident page.
func dashboardDeliveryDetail(
	m *delivery.Manager,
) func(id string) dashboard.DeliveryDetail {
	return func(id string) dashboard.DeliveryDetail {
		var out dashboard.DeliveryDetail
		for _, p := range m.PagerStatus(id) {
			out.Pager = append(out.Pager, dashboard.PagerRow{
				Provider: p.Provider, State: p.State,
				PagedAt: p.PagedAt, ClosedAt: p.ClosedAt,
				Reason: p.Reason,
			})
		}
		for provider, s := range m.SentTexts(id) {
			out.Sent = append(out.Sent, dashboard.SentMessage{
				Provider: provider, At: s.At, Kind: s.Kind,
				Text: s.Text, Cut: s.Cut,
			})
		}
		return out
	}
}

// likelyLine is the sentence of a cause read from the error line, empty
// when the message has none.
func likelyLine(m notification.Message) string {
	for _, line := range m.Lines {
		if strings.HasPrefix(line, compose.LikelyCausePrefix) {
			return line
		}
	}
	return ""
}
