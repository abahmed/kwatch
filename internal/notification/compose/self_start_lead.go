package compose

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// A workload that fails on its own (selfLead) and whose container
// stopped at start with a fatal line (explain.FatalStartLine, kept on
// the cause as SharedError) has its reason in that line: "api in
// staging is down: it stops at start with "PostgreSQL persistence
// requires connection string 'MainDb'"". The line is what the
// container wrote, not a guess, so it is said plainly at any certainty.
// It is the application's own words, which a Community message leaves
// out with the other proof, and a list (a roll-up, a digest) leaves out
// to keep each line short and to group the workloads alike.

// runtimeIntro is the runtime's own opening of a fatal line ("Unhandled
// exception.", "Uncaught Error:") and the exception type that follows
// it ("System.InvalidOperationException:"). Neither says what failed.
var runtimeIntro = regexp.MustCompile(`^(?i:(?:unhandled|uncaught) ` +
	`(?:exception|error|rejection)[.:]?\s+)?` +
	`(?:(?:[A-Za-z_]\w*\.)*\w*(?:Exception|Error):\s+)?`)

// selfStartClause is ": it stops at start with "…"" for the lead of a
// workload that fails on its own with a fatal line at start, or ": it
// is not built for this node's CPU (arm64)"; "" otherwise.
func selfStartClause(f caseFacts) string {
	c := f.p.Cause
	if f.community || f.inList || c == nil ||
		f.p.State == incident.Flapping ||
		!explain.FatalStartLine(c.SharedError) {
		return ""
	}
	if cpu := startCPUWords(f); cpu != "" {
		return ": it " + cpu
	}
	return ": it stops at start with " + quoted(startErrorCore(c.SharedError))
}

// startErrorCore is what a fatal line says failed, without the
// runtime's opening; the whole line when nothing would be left.
func startErrorCore(line string) string {
	line = strings.TrimSpace(line)
	if core := runtimeIntro.ReplaceAllString(line, ""); core != "" {
		return core
	}
	return line
}

// quotedBySelfLead reports an error line the self lead quotes already:
// the message says it once.
func quotedBySelfLead(f caseFacts, line string) bool {
	c := f.p.Cause
	if c == nil || selfStartClause(f) == "" || leadText(f) != selfLead(f) {
		return false
	}
	return strings.TrimSpace(line) == strings.TrimSpace(c.SharedError)
}
