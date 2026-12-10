package compose

import (
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/notification"
)

// maxAlertNames is how many alertnames a sentence lists before it says
// "and N more".
const maxAlertNames = 2

// alertClock says a time as the alert sentences do: 03:05, in UTC.
func alertClock(t time.Time) string { return t.UTC().Format("15:04") }

// alertNames lists alertnames: "A", "A and B", "A, B and 2 more".
func alertNames(names []string) string {
	switch {
	case len(names) <= 1:
		return strings.Join(names, "")
	case len(names) == 2:
		return names[0] + " and " + names[1]
	}
	rest := len(names) - maxAlertNames
	return strings.Join(names[:maxAlertNames], ", ") + " and " +
		strconv.Itoa(rest) + " more"
}

// alertsWithStatus returns the alerts of p with the status, oldest
// first.
func alertsWithStatus(
	p incident.Incident, status string,
) []incident.AlertEvidence {
	var out []incident.AlertEvidence
	resolved := status == incident.AlertResolved
	for _, a := range p.Alerts {
		if (a.Status == incident.AlertResolved) == resolved {
			out = append(out, a)
		}
	}
	return out
}

func alertnamesOf(alerts []incident.AlertEvidence) []string {
	names := make([]string, 0, len(alerts))
	for _, a := range alerts {
		names = append(names, a.Alertname)
	}
	return names
}

// alertWord is "alert" or "alerts" with the Prometheus prefix.
func alertWord(n int) string {
	if n == 1 {
		return "Prometheus alert"
	}
	return "Prometheus alerts"
}

// alertFiredSentences follow the cause sentence of an announcement:
// "Prometheus alert A fired at 03:05." The alert-only message writes
// its own.
func alertFiredSentences(f caseFacts) []sentence {
	firing := alertsWithStatus(f.p, incident.AlertFiring)
	if len(firing) == 0 || f.p.AlertOnly() {
		return nil
	}
	text := alertWord(len(firing)) + " " + alertNames(alertnamesOf(firing))
	if len(firing) == 1 {
		text += " fired at " + alertClock(firing[0].StartsAt) + "."
	} else {
		text += " fired."
	}
	return []sentence{{part: partCause, weight: 100, text: text}}
}

// alertUpdateSentences are the whole update when the news is an alert:
// a first alert that confirms the incident, or one that resolved while
// kwatch still sees the failure. They return nil without such news.
func alertUpdateSentences(f caseFacts) []sentence {
	var fired, resolved []string
	for _, e := range newEvents(f.p) {
		name, ok := strings.CutPrefix(e.Text, incident.AlertEventPrefix)
		switch {
		case !ok:
		case strings.HasSuffix(name, " fired"):
			fired = append(fired, strings.TrimSuffix(name, " fired"))
		case strings.HasSuffix(name, " resolved"):
			resolved = append(resolved,
				strings.TrimSuffix(name, " resolved"))
		}
	}
	subject := f.leadName(leadSubject(f))
	switch {
	case len(fired) > 0:
		return []sentence{{part: partLead, text: subject + ": " +
			alertWord(len(fired)) + " " + alertNames(fired) +
			" confirms it. Same cause, nothing new to do."}}
	case len(resolved) > 0 && f.p.FiringAlerts() == 0:
		return []sentence{{part: partLead, text: alertWord(len(resolved)) +
			" " + alertNames(resolved) + " resolved, but kwatch still " +
			"sees " + subject + " failing."}}
	}
	return nil
}

// alertResolvedSentences follow the lead of a resolve:
// "Prometheus alert A resolved at 03:41."
func alertResolvedSentences(f caseFacts) []sentence {
	done := alertsWithStatus(f.p, incident.AlertResolved)
	if len(done) == 0 {
		return nil
	}
	text := alertWord(len(done)) + " " + alertNames(alertnamesOf(done)) +
		" resolved"
	if len(done) == 1 && !done[0].EndsAt.IsZero() {
		text += " at " + alertClock(done[0].EndsAt)
	}
	return []sentence{{part: partCause, weight: 100, text: text + "."}}
}

// alertOnlyNote writes the message of an incident an alert opened and
// kwatch has no failure of its own for: the alert is the lead, then the
// cause when the on-demand investigation found one, or that it is not
// clear yet and what was checked.
func (w Writer) alertOnlyNote(
	d incident.Decision, f caseFacts,
) (string, []sentence) {
	p := f.p
	subject := f.leadName(p.Root)
	firing := alertsWithStatus(p, incident.AlertFiring)
	if d.Action == incident.Resolve {
		return notification.MarkerResolved, alertOnlyResolve(f, subject)
	}
	names := alertnamesOf(firing)
	if len(names) == 0 {
		names = alertnamesOf(p.Alerts)
	}
	var out []sentence
	if p.Cause != nil && p.Cause.Summary != "" {
		out = append(out, sentence{part: partLead, text: subject + ": " +
			strings.TrimSuffix(p.Cause.Summary, ".") + "."},
			sentence{part: partCause, text: alertWord(len(names)) + " " +
				alertNames(names) + " fired at " +
				alertClock(p.Alerts[0].StartsAt) + "."})
	} else {
		out = append(out, sentence{part: partLead,
			text: alertWord(len(names)) + " " + alertNames(names) +
				" fired for " + subject + "."},
			sentence{part: partCause, text: "The cause is not clear yet."},
			sentence{part: partConsequence, text: "kwatch checked: " +
				"pods, node, image and config are healthy and unchanged."})
	}
	out = append(out, sentence{part: partAction, text: "To see the " +
		"object's state and events, run " + describeCommand(p.Root)})
	return marker(p), out
}

func alertOnlyResolve(f caseFacts, subject string) []sentence {
	out := []sentence{{part: partLead,
		text: subject + " is healthy again."}}
	out = append(out, alertResolvedSentences(f)...)
	if f.p.Cause != nil && f.p.Cause.Summary != "" {
		out = append(out, sentence{part: partProof,
			text: "The cause is fixed."})
	}
	return append(out, sentence{part: partFollowUp, text: sentenceCase(
		"it was failing for " + humanDuration(failedSpan(f.p)) + ".")})
}

// describeCommand is the read-only kubectl command for the object.
func describeCommand(id inventory.EntityID) string {
	cmd := "kubectl describe " + string(id.Kind) + " " + id.Name
	if id.Namespace != "" {
		cmd += " -n " + id.Namespace
	}
	return cmd
}

// alertOnlyMessage fills msg for an alert-only incident.
func (w Writer) alertOnlyMessage(
	msg notification.Message, d incident.Decision, f caseFacts,
	now time.Time,
) notification.Message {
	mark, sentences := w.alertOnlyNote(d, f)
	if d.Action == incident.Resolve {
		msg.Status = notification.StatusResolved
	} else {
		msg.Status = status(f.p)
	}
	fill(&msg, mark, arrange(sentences))
	msg.Opens = d.Action == incident.Announce
	if !msg.Opens {
		msg.Opening = w.opening(d, now)
	}
	return msg
}
