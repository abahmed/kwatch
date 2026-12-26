package compose

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/feature"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// failingAPI is a deployment without a cause whose container has the
// given reason and evidence.
func failingAPI(
	reason string, evidence ...detection.Evidence,
) incident.Incident {
	id := inventory.CoreID(kube.KindDeployment, "x", "api")
	container := inventory.CoreID(kube.KindContainer, "x", "api-1/app")
	return incident.Incident{
		ID: "short-1", Root: id, Tier: incident.Notify,
		State: incident.Open, Opened: writerNow,
		Members: members(detection.Finding{Entity: container,
			Reason: reason, Severity: detection.Warning,
			Since: writerNow, Summary: "Container is failing",
			Evidence: evidence}),
	}
}

func said(label, value string) detection.Evidence {
	return detection.Evidence{Label: label, Value: value}
}

func ownMemoryCause(p incident.Incident) incident.Incident {
	p.Cause = &rootcause.CauseRecord{Root: p.Root, Score: 0.95,
		Rule: "memory-limit-too-low"}
	return p
}

func TestShortSaysTheErrorALeadLeavesOut(t *testing.T) {
	p := failingAPI(reasons.CrashLoopBackOff,
		said("error", "the worker gave up"))

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Short, "api in x")
	assert.Contains(t, msg.Short,
		`It fails with "the worker gave up".`)
}

func TestShortSaysTheCauseOfAWorkloadThatNeverWorked(t *testing.T) {
	p := ownMemoryCause(createdWorkload(kube.KindDeployment,
		reasons.CrashLoopBackOff, 0))
	p.Cause.Change = &inventory.Change{Entity: p.Root, Created: true,
		At: p.Members[firstKey(p)].Since}

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Short, "has never worked")
	assert.Contains(t, msg.Short,
		"its memory limit is too low for normal use.")
}

func firstKey(p incident.Incident) detection.Key {
	for key := range p.Members {
		return key
	}
	return detection.Key{}
}

func TestShortKeepsALeadThatSaysWhy(t *testing.T) {
	p := ownMemoryCause(failingAPI(reasons.OOMKilled,
		said("error", "signal: killed")))

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Short, "because its memory limit is too low")
	assert.NotContains(t, msg.Short, "signal: killed")
}

func TestShortOfAResolveIsTheLead(t *testing.T) {
	p := failingAPI(reasons.CrashLoopBackOff,
		said("error", "panic: boom"))
	p.State = incident.Resolved
	msg := Writer{}.Write(incident.Decision{Action: incident.Resolve,
		Incident: p, Reason: "recovered"}, writerNow)

	assert.NotContains(t, msg.Short, "panic")
}

func TestShortStaysShortAndRedacted(t *testing.T) {
	long := "cannot connect password=hunter2secret " +
		strings.Repeat("to the database server ", 12)
	p := failingAPI(reasons.CrashLoopBackOff, said("error", long))

	msg := Writer{}.Write(announce(p), writerNow)

	assert.Contains(t, msg.Short, "It fails with")
	assert.NotContains(t, msg.Short, "hunter2secret")
	assert.NotContains(t, msg.Short, "\n")
	assert.LessOrEqual(t, utf8.RuneCountInString(msg.Short), maxShort)
	assert.True(t, strings.HasSuffix(msg.Short, `".`), msg.Short)
}

func TestCommunityShortTellsNoMoreThanItsNote(t *testing.T) {
	p := ownMemoryCause(createdWorkload(kube.KindDeployment,
		reasons.CrashLoopBackOff, 0))
	community := Writer{}.ForEdition(feature.CommunityEntitlements(), true)

	msg := community.Write(announce(p), writerNow)

	assert.NotContains(t, msg.Short, "too low")
	assert.NotContains(t, msg.Note, "too low")
}

func TestShortPrefersTheQuoteToACategory(t *testing.T) {
	sentences := []sentence{{part: partLead, text: "api keeps crashing."},
		{part: partCause, reason: reasonCategory,
			text: "Likely cause: a connection that does not arrive."},
		{part: partProof, reason: reasonWords,
			text: "It fails with " + quoted("lost its socket") + "."}}

	got := shortText(notification.Message{Marker: "!"}, sentences)

	assert.Equal(t,
		`! api keeps crashing. It fails with "lost its socket".`, got)
}

func TestShortSkipsANoteThatRepeatsTheLead(t *testing.T) {
	sentences := []sentence{{part: partLead, text: "n2 has not reported."},
		{part: partProof, reason: reasonWords, text: "It reports " +
			quoted("Kubelet stopped posting node status.") + "."}}

	got := shortText(notification.Message{Marker: "!"}, sentences)

	assert.Equal(t, "! n2 has not reported.", got)
}

// An error line that fits whole only without its introduction is told
// whole; one that never fits keeps the introduction and is cut.
func TestShortTellsAWholeErrorBeforeItsIntroduction(t *testing.T) {
	proof := func(words string) []sentence {
		return []sentence{{part: partLead, text: strings.Repeat("a", 80)},
			{part: partProof, reason: reasonWords,
				text: "The last run of web-577d7d7dbc-m55j8/app exited " +
					"with code 3 after logging " + quoted(words) + "."}}
	}
	msg := notification.Message{Marker: "!"}
	whole := `Exception in thread "main" ` +
		"java.lang.OutOfMemoryError: Java heap space"
	assert.Contains(t, shortText(msg, proof(whole)),
		` It reports "`+whole+`".`)
	cut := shortText(msg, proof(strings.Repeat("word ", 40)))
	assert.Contains(t, cut, " The last run of web-")
	assert.LessOrEqual(t, utf8.RuneCountInString(cut), maxShort)
}

// An introduction that tells a fact of its own stays, and so does one
// whose error has only a few words of its own.
func TestShortKeepsAnIntroductionThatSaysSomething(t *testing.T) {
	msg := notification.Message{Marker: "!"}
	for _, proof := range []string{
		"14 pods can't start on 3 nodes: no free pod IPs. Their events " +
			"say " + quoted("failed to assign an IP address to container"),
		"It fails with " + quoted(`Failed to inspect image "worker:3" `+
			"of registry.example.com: rpc error: code = Unknown "+
			"desc = layer not known"),
	} {
		got := shortText(msg, []sentence{
			{part: partLead, text: strings.Repeat("a", 90)},
			{part: partProof, reason: reasonWords, text: proof + "."}})
		assert.Contains(t, got, proof[:12])
		assert.NotContains(t, got, "It reports")
	}
}
