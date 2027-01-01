package investigate

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const missingTag = "registry.example.com/web:1.8.2"

// notFoundPull is the kubelet's Failed event of a tag the registry
// does not have.
const notFoundPull = "Failed to pull image \"" + missingTag + "\": " +
	"rpc error: code = NotFound desc = failed to pull and unpack " +
	"image \"" + missingTag + "\": failed to resolve reference \"" +
	missingTag + "\": " + missingTag + ": not found"

// registrySection is the report's registry section of r.
func registrySection(t *testing.T, r Result) incident.Section {
	t.Helper()
	for _, s := range r.Report {
		if s.Check == incident.CheckRegistry {
			return s
		}
	}
	require.Fail(t, "no registry section", "%+v", r.Report)
	return incident.Section{}
}

// A pull the registry answers "not found" is shown as what it is: the
// tag is not in the registry, which image, which container and the
// kubelet's words, never a bare "pull: image".
func TestInvestigateRegistryShowsTheMissingTag(t *testing.T) {
	builder := kube.ContainerID("shop", "web-builder-1", "app")
	p := incidentOf(inventory.CoreID(kube.KindDeployment, "shop",
		"web-builder"), finding(builder, "ImagePull",
		detection.Evidence{Label: "message",
			Value: "Back-off pulling image \"" + missingTag + "\""},
		detection.Evidence{Label: detection.EvidencePullError,
			Value: notFoundPull},
		detection.Evidence{Label: "image", Value: missingTag}))

	_, r := planAndRun(t, Sources{Model: testModel(t)}, p)

	got := evidenceOf(r, incident.FactPull)
	require.Len(t, got, 1)
	assert.Equal(t, "image", got[0].Text)
	section := registrySection(t, r)
	assert.Equal(t, incident.SectionOK, section.Status)
	assert.Equal(t, []incident.SectionFact{
		{Label: "Pull fails",
			Value: "the image or tag is not in the registry"},
		{Label: "Image", Value: missingTag},
		{Label: "Container", Value: "web-builder-1/app"},
		{Label: "Kubelet says", Value: notFoundPull},
	}, section.Facts)
}

// Only members that fail a pull are read: a caller's own timeout,
// sorted first, is not the registry's answer.
func TestInvestigateRegistryReadsOnlyPullFailures(t *testing.T) {
	caller := kube.ContainerID("shop", "api-1", "fetch")
	builder := kube.ContainerID("shop", "web-builder-1", "app")
	p := incidentOf(inventory.CoreID(kube.KindDeployment, "shop",
		"web-builder"),
		finding(caller, "CrashLoop", detection.Evidence{
			Label: detection.EvidenceError,
			Value: "dial tcp 10.0.0.1:443: i/o timeout"}),
		finding(builder, "ImagePull", detection.Evidence{
			Label: detection.EvidencePullError, Value: notFoundPull}))

	_, r := planAndRun(t, Sources{Model: testModel(t)}, p)

	got := evidenceOf(r, incident.FactPull)
	require.Len(t, got, 1)
	assert.Equal(t, "image", got[0].Text)
	assert.Contains(t, registrySection(t, r).Facts, incident.SectionFact{
		Label: "Image", Value: missingTag})
}

// A pull failure with no answer kwatch can classify adds nothing.
func TestInvestigateRegistryWithoutAnAnswerIsAbsent(t *testing.T) {
	builder := kube.ContainerID("shop", "web-builder-1", "app")
	p := incidentOf(builder, finding(builder, "ImagePull",
		detection.Evidence{Label: "message",
			Value: "Back-off pulling image \"web:2\""}))

	_, r := planAndRun(t, Sources{Model: testModel(t)}, p)

	assert.Empty(t, evidenceOf(r, incident.FactPull))
	assert.Equal(t, incident.SectionAbsent, registrySection(t, r).Status)
}
