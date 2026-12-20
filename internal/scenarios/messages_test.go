package scenarios

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
)

// messagesPath is where a scenario's delivered notes are kept.
func messagesPath(name string) string {
	return filepath.Join("testdata", "messages", name+".golden")
}

// scenarioNotes renders every message a replay delivered, one note per
// paragraph, with the time and the decision that sent it.
func scenarioNotes(t *testing.T, name string) string {
	t.Helper()
	_, _, result := replayScenario(t, labelledDir, name)
	return renderNotes(result)
}

// renderNotes renders every message of a replay, one note per
// paragraph, with the time and the decision that sent it.
func renderNotes(result replay.Result) string {
	var b strings.Builder
	followups := result.Followups
	write := func(at time.Time, reason incident.Reason,
		m notification.Message) {
		b.WriteString(at.Format("15:04:05") + " " + string(reason) + "\n")
		b.WriteString(m.Note + "\n" + m.Short + "\n")
		b.WriteString(layout(m) + "\n")
	}
	for i, m := range result.Messages {
		// A follow-up goes where its time puts it among the messages.
		for len(followups) > 0 && followups[0].At.Before(result.Times[i]) {
			write(followups[0].At, followups[0].Decision.Reason,
				followups[0].Message)
			followups = followups[1:]
		}
		write(result.Times[i], result.Decisions[i].Reason, m)
	}
	for _, f := range followups {
		write(f.At, f.Decision.Reason, f.Message)
	}
	return b.String()
}

// layout is how the message reads as Markdown: the same words as the
// note, split into lines with bold names, code spans and a code block.
// Each line starts with "| " so it is not mistaken for the note.
func layout(m notification.Message) string {
	text := m.Render(notification.MarkdownDialect(nil, "\n"))
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("| "+l, " ")
	}
	return strings.Join(lines, "\n")
}

// TestScenarioMessagesGolden keeps the wording of every message each
// scenario sends. After a deliberate wording change, regenerate with:
//
//	go test ./internal/scenarios -run 'TestScenarioMessagesGolden/name$' -update
//
// and review the diff like any other code change.
func TestScenarioMessagesGolden(t *testing.T) {
	requireScopedUpdate(t)
	runParallelUnlessUpdating(t)
	for _, s := range library() {
		name := s.expect.Name
		t.Run(name, func(t *testing.T) {
			runParallelUnlessUpdating(t)
			got := scenarioNotes(t, name)
			path := messagesPath(name)
			if *update {
				writeGolden(t, path, got)
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden file; run with -update: %v", err)
			}
			if got != string(want) {
				t.Errorf("messages changed\n got:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

func writeGolden(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// unreadable matches what a person must never read in a note: explain's
// summaries ("explains 2 failures"), mode identifiers
// ("(Config.MemoryLimitTooLow)") and broken acronyms ("tLS").
var unreadable = regexp.MustCompile(
	`explains \d+ failure|\([A-Z][a-z]+\.[A-Z]\w*\)|\b[a-z][A-Z]{2,}\b`)

// TestScenarioMessagesAreReadable checks every scenario message for
// leaked identifiers and wrong resolutions.
func TestScenarioMessagesAreReadable(t *testing.T) {
	t.Parallel()
	for _, s := range library() {
		name := s.expect.Name
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, result := replayScenario(t, labelledDir, name)
			for _, m := range result.Messages {
				if found := unreadable.FindString(m.Note); found != "" {
					t.Errorf("note shows %q: %s", found, m.Note)
				}
				if strings.Contains(m.Note, "Node") &&
					strings.Contains(m.Note, "gone") &&
					strings.Contains(m.Note, "healthy again") {
					t.Errorf("a deleted node is not healthy: %s", m.Note)
				}
			}
		})
	}
}
