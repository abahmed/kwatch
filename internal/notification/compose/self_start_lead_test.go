package compose

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// tankStartError is the line a .NET workload stopped with at start.
const tankStartError = "Unhandled exception. " +
	"System.InvalidOperationException: PostgreSQL persistence " +
	"requires connection string 'MainDb'"

// selfStart is api in staging, paging, failing on its own: no replica
// is ready, its container stops at start with line, and its liveness
// check fails.
func selfStart(line string) incident.Incident {
	now := writerNow
	root := inventory.CoreID(kube.KindDeployment, "staging", "api")
	app := kube.ContainerID("staging", "api-7d9-x", "app")
	live := detection.Finding{Entity: app,
		Reason: reasons.LivenessProbeFailed, Severity: detection.Critical,
		Mode: detection.ModeProbe, Since: now.Add(-10 * time.Minute),
		Summary: "Liveness probe failed",
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceError, Value: line}}}
	down := detection.Finding{Entity: root,
		Reason: reasons.DeploymentUnavailable, Severity: detection.Critical,
		Since:   now.Add(-10 * time.Minute),
		Summary: "Deployment has no ready replica"}
	return incident.Incident{ID: "inc-15789", Root: root,
		Tier: incident.Page, State: incident.Open,
		Opened:  now.Add(-10 * time.Minute),
		Members: members(live, down),
		Cause: &rootcause.CauseRecord{Rule: explain.RuleSelf,
			Root: root, Score: rootcause.High, SharedError: line}}
}

// A workload down on its own, whose logs say why it stops at start,
// carries that reason in its title, without the runtime's boilerplate,
// and says the line once.
func TestSelfLeadCarriesTheStartError(t *testing.T) {
	w := Writer{}
	msg := w.Write(announce(selfStart(tankStartError)), writerNow)

	assert.Equal(t, "api in staging is down: it stops at start with "+
		`"PostgreSQL persistence requires connection string `+
		`'MainDb'".`, plainQuotes(msg.Title))
	assert.Equal(t, 1, strings.Count(msg.Note, "MainDb"), msg.Note)

	title := w.ProblemTitle(selfStart(tankStartError), nil, writerNow)
	assert.Contains(t, title, "'MainDb'")
	assert.LessOrEqual(t, utf8.RuneCountInString(title), maxProblemTitle)
}

// The quoted line loses its credentials, as every quote does, and a
// long one is cut on a word.
func TestSelfLeadStartErrorIsRedactedAndBounded(t *testing.T) {
	secret := "Unhandled exception. System.Exception: invalid " +
		"configuration: password=hunter2 " + strings.Repeat("word ", 60)
	msg := Writer{}.Write(announce(selfStart(secret)), writerNow)

	title := plainQuotes(msg.Title)
	assert.NotContains(t, title, "hunter2")
	assert.Contains(t, title, `stops at start with "invalid configuration`)
	assert.True(t, strings.HasSuffix(title, `word…".`), title)
}

// The Community title stays minimal: the application's own words are
// proof, which only Pro tells.
func TestSelfLeadStartErrorIsProDetail(t *testing.T) {
	msg := Writer{Community: true}.Write(
		announce(selfStart(tankStartError)), writerNow)

	assert.Equal(t, "api in staging is down.", msg.Title)
	assert.NotContains(t, msg.Note, "MainDb")
}

// Without a line that stops a program at start, the lead is the state.
func TestSelfLeadWithoutAStartErrorIsTheState(t *testing.T) {
	p := selfStart("")
	msg := Writer{}.Write(announce(p), writerNow)

	assert.Equal(t, "api in staging is down.", msg.Title)
}

// A list (a roll-up, a digest) keeps each line short, so workloads that
// fail alike still read as one line: the quote is the alert's own.
func TestSelfLeadStartErrorStaysOutOfLists(t *testing.T) {
	msg := Writer{}.listWriter().Write(
		announce(selfStart(tankStartError)), writerNow)

	assert.Equal(t, "api in staging is down.", msg.Title)
}
