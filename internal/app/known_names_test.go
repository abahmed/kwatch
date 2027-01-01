package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/config"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/redact"
)

// attachmentName is a CSI VolumeAttachment's generated name, "csi-"
// and a SHA-256: alone it reads as a random secret.
const attachmentName = "csi-d81f405e127b1e7f28d52a6f56c4b173c53b496061a8" +
	"e2501adeb3a73fa25f4d"

// An evidence line that names an object kwatch knows from the cluster
// keeps the name, though the object is not the incident's own; a
// secret beside it is still redacted.
func TestRedactionKeepsTheNamesOfObjectsInTheModel(t *testing.T) {
	line := "Volume pvc-1 is still attached by volumeattachment " +
		attachmentName + " to node-a"
	require.Contains(t, redact.Evidence(line), redact.Placeholder,
		"an unknown name looks random")

	p := testBuild(t, &config.Config{})
	_, err := p.model.Apply(inventory.Observation{
		Kind:   inventory.Observed,
		Entity: inventory.CoreID(kube.KindVolumeAttachment, "", attachmentName),
		Source: "test"})
	require.NoError(t, err)

	assert.Equal(t, line, redact.Evidence(line))
	assert.Equal(t, "token=[redacted]",
		redact.Evidence("token="+attachmentName))
	secret := "q8Zt3VnR0yXw5LmK2pJd7HsB9cFg4ToU1eAi6WkY"
	assert.Equal(t, line+" with [redacted]",
		redact.Evidence(line+" with "+secret))
}
