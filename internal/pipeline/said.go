package pipeline

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/redact"
)

// Said is the account of incident p line by line, for the dashboard,
// from m: the announcement as written now (an update or a resolve
// carries it in Opening), without its status marker and links,
// redacted like the message channels but for the names of p's
// objects.
func Said(m notification.Message, p incident.Incident) []incident.SaidLine {
	if m.Opening != nil {
		m = *m.Opening
	}
	names := objectNames(p)
	var out []incident.SaidLine
	for _, b := range m.Doc {
		if slices.ContainsFunc(b.Spans, isLink) {
			continue
		}
		text := b.Text()
		if len(out) == 0 {
			text = strings.TrimPrefix(text, m.Marker+" ")
		}
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		out = append(out, incident.SaidLine{
			Text: redact.CredentialsKeepingNames(text, names),
			Code: b.Kind == notification.CodeBlock, Action: b.Action,
			Why: b.Why})
	}
	return out
}

func isLink(s notification.Span) bool { return s.Style == notification.Link }
