package redact

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// knownName is a generated object name the cluster has, unlike
// hashName, which no test installs as known.
const knownName = "csi-c52d0ff2a345414823716ec2b2993d82ea7ea8776b1beb" +
	"209709be9e5309123d"

func keepKnown(t *testing.T, names ...string) {
	t.Helper()
	KeepKnownNames(func(token string) bool {
		for _, name := range names {
			if token == name {
				return true
			}
		}
		return false
	})
	t.Cleanup(func() { KeepKnownNames(nil) })
}

func TestEntropyKeepsTheNamesTheClusterHas(t *testing.T) {
	line := "Volume pvc-1 is attached by " + knownName + " on node-a."
	require.Equal(t, "Volume pvc-1 is attached by [redacted] on node-a.",
		Evidence(line))

	keepKnown(t, knownName)

	assert.Equal(t, line, Evidence(line))
	assert.Equal(t, line, Credentials(line))
	assert.Equal(t, "kubectl describe volumeattachment/"+knownName,
		Evidence("kubectl describe volumeattachment/"+knownName))
	KeepKnownNames(nil)
	assert.Contains(t, Evidence(line), Placeholder)
}

func TestEntropyStillRedactsSecretsBesideKnownNames(t *testing.T) {
	keepKnown(t, knownName)
	tests := []struct{ name, in, want string }{
		{"hex beside a name", "denied " + hexSecret + " for " + knownName,
			"denied [redacted] for " + knownName},
		{"base64 beside a name", "sent " + base64Secret + " to " +
			knownName, "sent [redacted] to " + knownName},
		{"a longer token holding the name", "got " + knownName + "9e0d",
			"got [redacted]"},
		{"a key rule over a name", "token=" + knownName,
			"token=[redacted]"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, Evidence(tc.in))
		})
	}
}

func TestLooksRandomIsWhatTheEntropyRuleMasks(t *testing.T) {
	for _, token := range []string{knownName, hashName, hexSecret,
		base64Secret} {
		assert.True(t, LooksRandom(token), token)
		assert.Contains(t, Evidence(token), Placeholder, token)
	}
	for _, token := range []string{"web-7d9f8b6c5d-x2x4z",
		"ip-10-0-3-96.eu-west-1.compute.internal",
		"pvc-93d55e28-a0df-4b41-8f44-1156dea0aed3",
		"93d55e28-a0df-4b41-8f44-1156dea0aed3"} {
		assert.False(t, LooksRandom(token), token)
		assert.Equal(t, token, Credentials(token), token)
	}
	// A path is judged segment by segment: as a whole it is no token.
	assert.False(t, LooksRandom("api-5d4f8b7c9d-x2x4z/"+knownName))
}
