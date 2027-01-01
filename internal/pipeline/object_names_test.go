package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/redact"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// attachName is a generated VolumeAttachment name whose hash happens
// to pass the entropy floor: alone it reads as a random secret.
const attachName = "csi-0520220e0f12bb847b57ad4bb3dfe908368a1057a7028b" +
	"92186e73769fe3cc62"

// stepSecret is a secret-looking token in a step's text.
const stepSecret = "4f3c2a9e8b7d6c5f1a0e9d8c7b6a5f4e3d2c1b0a"

const patchCmd = "kubectl patch volumeattachment " + attachName +
	` --type=merge -p '{"metadata":{"finalizers":null}}'`

// attachIncident is a stuck VolumeAttachment, the root and only member.
func attachIncident() incident.Incident {
	root := inventory.EntityID{Kind: kube.KindVolumeAttachment,
		Name: attachName}
	f := detection.Finding{Entity: root,
		Reason: reasons.VolumeDetachFailure}
	return incident.Incident{ID: "va", Root: root,
		Members: map[detection.Key]detection.Finding{f.Key(): f}}
}

func attachMessage() notification.Message {
	return notification.Message{
		Steps: []notification.Step{
			{Text: "Remove its finalizer", Command: patchCmd,
				Mutating: true},
			{Text: "The driver said " + stepSecret}},
		Doc: []notification.Block{
			{Spans: []notification.Span{{Text: "It holds " + stepSecret}}},
			{Kind: notification.CodeBlock,
				Spans: []notification.Span{{Text: patchCmd}}}},
	}
}

func TestFixStepsKeepTheIncidentsObjectNames(t *testing.T) {
	require.Contains(t, redact.Credentials(patchCmd), redact.Placeholder,
		"the name alone looks random")

	got := FixSteps(attachMessage(), attachIncident())

	require.Len(t, got, 2)
	assert.Equal(t, patchCmd, got[0].Command)
	assert.Equal(t, "The driver said [redacted]", got[1].Text)
	other := FixSteps(attachMessage(), incident.Incident{})
	assert.Contains(t, other[0].Command, redact.Placeholder,
		"only the incident's own names are kept")
}

func TestSaidKeepsTheIncidentsObjectNames(t *testing.T) {
	got := Said(attachMessage(), attachIncident())

	require.Len(t, got, 2)
	assert.Equal(t, "It holds [redacted]", got[0].Text)
	assert.Equal(t, patchCmd, got[1].Text)
	assert.True(t, got[1].Code)
}

func TestAuditStepsKeepTheIncidentsObjectNames(t *testing.T) {
	m := attachMessage()

	got, _ := auditSteps(m.Steps, objectNames(attachIncident()))

	require.Len(t, got, 2)
	assert.Equal(t, patchCmd, got[0].Command)
	assert.Equal(t, "The driver said [redacted]", got[1].Text)
}

func TestObjectNamesAreEveryObjectTheIncidentIsAbout(t *testing.T) {
	id := func(name string) inventory.EntityID {
		return inventory.EntityID{Kind: kube.KindPod, Namespace: "shop",
			Name: name}
	}
	p := attachIncident()
	p.Subject = id("subject")
	p.Cause = &rootcause.CauseRecord{Root: id("cause")}
	p.Merged = []inventory.EntityID{id("merged")}
	p.Serving = []inventory.EntityID{id("serving")}
	p.Impact = []inventory.EntityID{id("impact"), {}}

	got := objectNames(p)

	assert.ElementsMatch(t, []string{attachName, "subject", "cause",
		attachName, "merged", "serving", "impact"}, got)
}
