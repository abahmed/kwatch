package redact

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hashName is a generated object name, "csi-" and a SHA-256, whose
// characters happen to pass the entropy floor: alone it reads as a
// random secret.
const hashName = "csi-0520220e0f12bb847b57ad4bb3dfe908368a1057a7028b" +
	"92186e73769fe3cc62"

const (
	hexSecret    = "4f3c2a9e8b7d6c5f1a0e9d8c7b6a5f4e3d2c1b0a"
	base64Secret = "q8Zt3VnR0yXw5LmK2pJd7HsB9cFg4ToU1eAi6WkY"
)

func TestEntropyKeepsTheObjectNamesItIsGiven(t *testing.T) {
	names := []string{"web-1", hashName}
	cmd := "kubectl patch volumeattachment " + hashName +
		` --type=merge -p '{"metadata":{"finalizers":null}}'`
	require.Contains(t, Credentials(cmd), Placeholder,
		"the name alone looks random")

	for _, text := range []string{
		cmd,
		"VolumeAttachment " + hashName + " is stuck deleting.",
		"kubectl describe volumeattachment/" + hashName,
	} {
		assert.Equal(t, text, CredentialsKeepingNames(text, names))
		assert.Equal(t, text, EvidenceKeepingNames(text, names))
	}
	assert.Contains(t, Credentials(cmd), Placeholder,
		"a kept name lasts one call")
}

func TestEntropyStillRedactsSecretsBesideKeptNames(t *testing.T) {
	names := []string{hashName}
	tests := []struct{ name, in, want string }{
		{"hex in a log line",
			"upstream denied " + hexSecret + " for " + hashName,
			"upstream denied [redacted] for " + hashName},
		{"base64 in a log line",
			"sent " + base64Secret + " to " + hashName,
			"sent [redacted] to " + hashName},
		{"a longer token holding the name",
			"got " + hashName + "9e0d", "got [redacted]"},
		{"a key rule over a name", "token=" + hashName,
			"token=[redacted]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, CredentialsKeepingNames(tc.in, names))
			assert.Equal(t, tc.want, EvidenceKeepingNames(tc.in, names))
		})
	}
}
