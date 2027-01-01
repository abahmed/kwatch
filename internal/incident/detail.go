package incident

import (
	"time"
	"unicode/utf8"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxFacts bounds how many captured lines an incident keeps.
const maxFacts = 25

// maxFactLength bounds how many bytes each captured line may occupy.
const maxFactLength = 512

// maxSaidLines bounds the lines of an Account.
const maxSaidLines = 30

// Account is what the latest announcement of an incident says, kept
// line by line so the dashboard page carries the same facts as the
// message, in the same words. At is when it was written: counts and
// spans in it ("two restarts") are as of then. Already redacted.
type Account struct {
	At    time.Time
	Lines []SaidLine `json:",omitempty"`
}

// SaidLine is one line of an Account. Code is verbatim text (a command
// or a long quote); Action marks what to do, Why the cause and its proof.
type SaidLine struct {
	Text   string
	Code   bool `json:",omitempty"`
	Action bool `json:",omitempty"`
	Why    bool `json:",omitempty"`
}

// boundAccount keeps at most maxSaidLines lines, each cut to
// maxFactLength.
func boundAccount(a Account) Account {
	lines := a.Lines[:min(len(a.Lines), maxSaidLines)]
	a.Lines = make([]SaidLine, len(lines))
	for i, l := range lines {
		l.Text = truncateRunes(l.Text, maxFactLength)
		a.Lines[i] = l
	}
	return a
}

// Detail is what the pipeline keeps on an incident for the dashboard
// detail page: the composer's headline, the runbook link and captured
// lines, all already redacted.
type Detail struct {
	Headline string
	DocsLink string
	// Likely is the sentence of a cause read from the error line
	// ("Likely cause: ..."); empty keeps the earlier one.
	Likely string
	Facts  []string
	// Steps are what the last message told the reader to do. Empty
	// keeps the earlier steps.
	Steps []FixStep
	// Said replaces the earlier account when it has lines.
	Said Account
	// Evidence and Correlation replace the earlier report when Evidence
	// is not empty.
	Evidence    []Section
	Correlation *Correlation
}

// FixStep is one suggested step: a sentence, and the exact command when
// the step is one.
type FixStep struct {
	Text    string `json:",omitempty"`
	Command string `json:",omitempty"`
	// Note is set when the step only helps with the one before it.
	Note bool `json:",omitempty"`
}

// maxSteps bounds the steps an incident keeps.
const maxSteps = 8

// StoreDetail records d on the incident. Empty headline or link keep the
// earlier value. Facts are appended once each, cut on a rune boundary and
// bounded to maxFacts (see mergeFacts). No-op for an unknown incident.
func (m *Manager) StoreDetail(id string, d Detail) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.incidents[id]
	if !ok {
		return
	}
	if d.Headline != "" {
		p.Headline = d.Headline
	}
	if d.DocsLink != "" {
		p.DocsLink = d.DocsLink
	}
	if d.Likely != "" {
		p.Likely = d.Likely
	}
	p.Facts = mergeFacts(p.Facts, d.Facts)
	if len(d.Steps) > 0 {
		p.Steps = boundSteps(d.Steps)
		p.Pending.stepsFor = stepsKey(p)
	}
	if len(d.Said.Lines) > 0 {
		p.Said = boundAccount(d.Said)
	}
	if len(d.Evidence) > 0 {
		p.Evidence, p.Correlation = d.Evidence, d.Correlation
	}
}

// boundSteps keeps at most maxSteps steps, each cut to maxFactLength.
func boundSteps(steps []FixStep) []FixStep {
	out := make([]FixStep, 0, min(len(steps), maxSteps))
	for _, s := range steps[:min(len(steps), maxSteps)] {
		out = append(out, FixStep{
			Text:    truncateRunes(s.Text, maxFactLength),
			Command: truncateRunes(s.Command, maxFactLength),
		})
	}
	return out
}

// mergeFacts appends the new lines that are not already held, bounded
// to maxFacts: the start of the trouble and the most recent lines (see
// kube.CapturedLines).
func mergeFacts(held, fresh []string) []string {
	seen := make(map[string]bool, len(held)+len(fresh))
	for _, f := range held {
		seen[f] = true
	}
	for _, f := range fresh {
		f = truncateRunes(f, maxFactLength)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		held = append(held, f)
	}
	return append([]string(nil), kube.CapturedLines(held, maxFacts)...)
}

// truncateRunes cuts s to at most limit bytes without splitting a rune.
func truncateRunes(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
