package pipeline

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/redact"
)

// RunbookStepPrefix starts the step compose writes for a configured
// runbook: "Runbook for <reason>: <url>".
const RunbookStepPrefix = "Runbook for "

// FixSteps are the steps of m, a message about p, without the runbook
// step, which the dashboard shows as its link, redacted like
// everything it serves but for the names of p's objects.
func FixSteps(m notification.Message, p incident.Incident) []incident.FixStep {
	var out []incident.FixStep
	names := objectNames(p)
	for _, s := range m.Steps {
		if strings.HasPrefix(s.Text, RunbookStepPrefix) && s.Command == "" {
			continue
		}
		out = append(out, incident.FixStep{
			Text:    redact.CredentialsKeepingNames(s.Text, names),
			Command: redact.CredentialsKeepingNames(s.Command, names),
			Note:    s.Note,
		})
	}
	return out
}
