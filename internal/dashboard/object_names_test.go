package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
)

// hashName is a generated VolumeAttachment name whose hash happens to
// pass the entropy floor: alone it reads as a random secret.
const hashName = "csi-0520220e0f12bb847b57ad4bb3dfe908368a1057a7028b" +
	"92186e73769fe3cc62"

// logSecret is a secret-looking token in a log line.
const logSecret = "4f3c2a9e8b7d6c5f1a0e9d8c7b6a5f4e3d2c1b0a"

const hashPatch = "kubectl patch volumeattachment " + hashName +
	` --type=merge -p '{"metadata":{"finalizers":null}}'`

// hashIncident is a stuck attachment: kwatch's title, step and account
// name it, and its captured log line holds a secret.
func hashIncident() incident.Incident {
	p := testIncident("va", "", 0)
	p.Root = inventory.EntityID{Kind: kube.KindVolumeAttachment,
		Name: hashName}
	f := detection.Finding{Entity: p.Root,
		Reason:  reasons.VolumeDetachFailure,
		Summary: "VolumeAttachment " + hashName + " cannot detach"}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}
	p.Problem = "VolumeAttachment " + hashName + " is stuck deleting"
	p.ProblemFull = p.Problem
	p.Steps = []incident.FixStep{{Text: "Remove its finalizer",
		Command: hashPatch}}
	p.Said = incident.Account{Lines: []incident.SaidLine{
		{Text: hashPatch, Code: true}}}
	p.Facts = []string{"detach failed: the driver said " + logSecret}
	return p
}

func TestDetailKeepsTheObjectNamesKwatchWrote(t *testing.T) {
	require.Contains(t, redact.Credentials(hashPatch), redact.Placeholder,
		"the name alone looks random")
	s := newTestServer(hashIncident())

	d := detailOf(t, s, "va")

	require.NotEmpty(t, d.FixSteps)
	assert.Equal(t, hashPatch, d.FixSteps[0].Command)
	assert.Contains(t, d.Title, hashName)
	assert.Contains(t, d.FullTitle, hashName)
	require.NotNil(t, d.Summary)
	require.NotNil(t, d.Summary.Said)
	assert.Equal(t, hashPatch, d.Summary.Said.Lines[0].Text)
	assert.Equal(t, []string{"detach failed: the driver said [redacted]"},
		d.CapturedLogLines, "a secret in a log line is still redacted")
	list := listOf(t, s, "/api/incidents?status=all")
	require.Len(t, list.Incidents, 1)
	assert.Contains(t, list.Incidents[0].Title, hashName)
}

func TestFindingTextKeepsTheObjectNames(t *testing.T) {
	p := hashIncident()
	f := detection.Finding{Entity: p.Root, Reason: "Other",
		Summary: "The driver of " + hashName + " said " + logSecret}
	p.Members = map[detection.Key]detection.Finding{f.Key(): f}

	got := findingText(p, "another title")

	assert.Equal(t, "The driver of "+hashName+" said [redacted]", got)
}

// Only the incident's own objects keep their names: the same text
// about another incident is redacted as before.
func TestNamedTextKeepsOnlyTheIncidentsNames(t *testing.T) {
	text := "VolumeAttachment " + hashName + " is stuck deleting"

	assert.Equal(t, text, namedText(hashIncident(), text, redact.Evidence))
	assert.Equal(t, "VolumeAttachment [redacted] is stuck deleting",
		namedText(testIncident("x", "shop", 0), text, redact.Evidence))
}
