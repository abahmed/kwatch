package providertest

import (
	"strings"

	"github.com/abahmed/kwatch/internal/notification"
)

// Key is the incident key of every fixture message.
const Key = "p-42"

// Announce is the first message of an incident.
func Announce() notification.Message {
	return notification.Message{
		Key: Key, Revision: 1, Status: notification.StatusCritical,
		Title:  "service-b crashed in shop",
		Lines:  []string{"service-b ran out of memory 3 times."},
		Marker: notification.MarkerPage,
		Short:  "🔴 service-b in shop is crash-looping.",
		Note: "🔴 service-b in shop is crash-looping. It ran out of " +
			"memory 3 times in 10 minutes. Try " +
			"kubectl -n shop describe pod service-b-1.",
		Output: []string{"panic: out of memory"},
		Route: notification.Route{
			Namespaces: []string{"shop"}, Reasons: []string{"OOMKilled"},
			Severity: "critical",
		},
	}
}

// Update is a later revision of the same incident.
func Update() notification.Message {
	m := Announce()
	m.Revision = 2
	m.Short = "🔴 service-b in shop is still crash-looping."
	m.Note = "🔴 service-b in shop is still crash-looping. It restarted " +
		"5 times now."
	return m
}

// Resolve closes the incident.
func Resolve() notification.Message {
	m := Announce()
	m.Revision = 3
	m.Status = notification.StatusResolved
	m.Marker = notification.MarkerResolved
	m.Output = nil
	m.Short = "✅ service-b in shop is healthy again."
	m.Note = "✅ service-b in shop is healthy again. It ran for 10 " +
		"minutes without a restart."
	return m
}

// Hostile carries markup and a broadcast mention, for escaping tests.
func Hostile() notification.Message {
	m := Announce()
	m.Short = "🔴 <b>service-i</b> & <script>alert(1)</script>"
	m.Note = "🔴 <b>service-i</b> & <script>alert(1)</script> @channel"
	return m
}

// Case is one step of the incident lifecycle.
type Case struct {
	Name    string
	Message notification.Message
}

// Lifecycle returns announce, update and resolve, in order.
func Lifecycle() []Case {
	return []Case{
		{Name: "announce", Message: Announce()},
		{Name: "update", Message: Update()},
		{Name: "resolve", Message: Resolve()},
	}
}

// Summary is a startup summary: one message listing problems that already
// existed at startup, each of which has its own conversation.
func Summary() notification.Message {
	return notification.Message{
		Key:      notification.SummaryKeyPrefix + "20260102T030405.000Z",
		Revision: 1, Status: notification.StatusWarning,
		Title: "kwatch started and found 2 problems",
		Short: "🟠 kwatch started and found 2 problems.",
		Note:  "🟠 kwatch started and found 2 problems that were there.",
	}
}

// Rich is an incident with structured blocks: a headline with bold
// names, a quoted pod error, a line with the affected service and the
// suggested command in a code block. The pod text is hostile on purpose:
// it holds markup and a broadcast mention.
func Rich() notification.Message {
	m := Announce()
	m.Note = "🔴 service-b in shop is crash-looping. It said " +
		"\"boom *x* @channel\". Service service-a can't serve traffic. " +
		"Run kubectl logs service-b -n shop"
	m.Doc = []notification.Block{
		{Kind: notification.Para, Spans: []notification.Span{
			{Text: "🔴 "},
			{Text: "service-b", Style: notification.Bold},
			{Text: " in "},
			{Text: "shop", Style: notification.Bold},
			{Text: " is crash-looping."}}},
		{Kind: notification.Para, Spans: []notification.Span{
			{Text: "It said "},
			{Text: "boom *x* @channel", Style: notification.Code},
			{Text: "."}}},
		{Kind: notification.Para, Spans: []notification.Span{
			{Text: "Service "},
			{Text: "service-a", Style: notification.Bold},
			{Text: " can't serve traffic. Run"}}},
		{Kind: notification.CodeBlock, Spans: []notification.Span{
			{Text: "kubectl logs service-b -n shop"}}},
	}
	m.Output = nil
	return m
}

// FixCommand is the command of ProFix's fix.
const FixCommand = "kubectl set resources deployment/service-b -n shop " +
	"-c app --limits=memory=384Mi"

// ProFix is a Pro announcement whose proof is longer than any chat
// limit and that ends with a pinned fix: every provider with a length
// limit must keep the cause and the fix whole and cut the proof.
func ProFix() notification.Message {
	m := Announce()
	doc := []notification.Block{{Kind: notification.Para,
		Spans: []notification.Span{{Text: m.Short}}}}
	for i := 0; i < 60; i++ {
		doc = append(doc, notification.Block{Kind: notification.Bullet,
			Spans: []notification.Span{{Text: "Memory climbed from " +
				"118Mi to 255Mi before kill " + strings.Repeat("·", 60)}}})
	}
	doc = append(doc,
		notification.Block{Kind: notification.Para, Pinned: true,
			Spans: []notification.Span{{Text: "Raise the limit above " +
				"the observed peak (changes the cluster):"}}},
		notification.Block{Kind: notification.CodeBlock, Pinned: true,
			Spans: []notification.Span{{Text: FixCommand}}})
	m.Doc = doc
	m.Steps = []notification.Step{{Text: "Raise the limit",
		Command: FixCommand, Mutating: true}}
	m.Output = []string{strings.Repeat("cache warm: 41882 entries ", 40)}
	return m
}

// ProEvidence is a Pro announcement with the evidence summary that
// Teams, email and the webhook lay out themselves.
func ProEvidence() notification.Message {
	m := ProFix()
	m.Output = []string{"cache warm: 41882 entries",
		"cache warm: 96310 entries <@everyone>"}
	m.Evidence = &notification.Evidence{Confirmed: true, Checks: 5,
		Facts: []string{
			"The last run of service-b-1/app ended OOMKilled, exit code 137.",
			"Memory climbed from 118Mi to 255Mi in 9 minutes.",
		},
		Quote: &notification.Quote{Container: "app", Run: "previous",
			Lines: m.Output},
		Fix: []notification.EvidenceStep{{Text: "Raise the memory limit " +
			"to 384Mi, half again above the observed peak of 255Mi " +
			"(changes the cluster)", Command: FixCommand, Mutating: true}},
	}
	return m
}
