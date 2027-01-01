package dashboard

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/redact"
)

// SummarySaid is what the latest announcement says of the incident, in
// the message's own words: cause, change and author, quoted error, fix,
// command and proof. At is when it was written.
type SummarySaid struct {
	At    time.Time  `json:"at,omitzero"`
	Lines []SaidLine `json:"lines"`
}

// SaidLine is one line. Code is verbatim text; Action says what to do.
type SaidLine struct {
	Text   string `json:"text"`
	Code   bool   `json:"code,omitempty"`
	Action bool   `json:"action,omitempty"`
}

// saidOf is p's account, redacted again but for the names of its
// objects; nil without one.
func saidOf(p incident.Incident) *SummarySaid {
	if len(p.Said.Lines) == 0 {
		return nil
	}
	names := objectNames(p)
	out := &SummarySaid{At: p.Said.At}
	for _, l := range p.Said.Lines {
		out.Lines = append(out.Lines, SaidLine{
			Text: redact.CredentialsKeepingNames(l.Text, names),
			Code: l.Code, Action: l.Action})
	}
	return out
}
