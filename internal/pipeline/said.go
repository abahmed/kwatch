package pipeline

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/redact"
)

// Said is the account of m's incident line by line, for the dashboard:
// the announcement as written now (an update or a resolve carries it in
// Opening), without its status marker and links, redacted like
// the message channels.
func Said(m notification.Message) []incident.SaidLine {
	if m.Opening != nil {
		m = *m.Opening
	}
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
		out = append(out, incident.SaidLine{Text: redact.Credentials(text),
			Code: b.Kind == notification.CodeBlock, Action: b.Action,
			Why: b.Why})
	}
	return out
}

func isLink(s notification.Span) bool { return s.Style == notification.Link }
