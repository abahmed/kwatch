package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
)

func TestRegistryAnswerKeepsTheEndOfALongPullError(t *testing.T) {
	long := "failed to pull and unpack image \"ghcr.io/a/b:1\": " +
		"failed to resolve reference: " + strings.Repeat("x", 300) +
		": 403 Forbidden"
	assert.Equal(t, "403 Forbidden", registryAnswer(long))
	one := strings.Repeat("y", 200)
	got := registryAnswer(one)
	assert.True(t, strings.HasPrefix(got, "…"))
	assert.Equal(t, maxAnswer+1, len([]rune(got)))
}

func TestUnsaidAnswerKeepsTheRegistrysAnswer(t *testing.T) {
	got := unsaidAnswer(caseFacts{}, `Back-off pulling image "x": `+
		"ErrImagePull: unexpected status: 401 Unauthorized")

	if assert.Len(t, got, 1) {
		assert.Contains(t, plainQuotes(got[0].text),
			`answers "401 Unauthorized".`)
	}
}

// A current kubelet's back-off note ends with the pull's error: a tag
// the registry does not have is worded from it, not dropped as noise.
func TestMissingImageIsReadFromTheBackOffNote(t *testing.T) {
	const ref = "registry.example.com/web:1.8.2"
	note := "Back-off pulling image \"" + ref + "\": ErrImagePull: " +
		"failed to resolve reference \"" + ref + "\": " + ref +
		": not found"
	f := detection.Finding{Evidence: []detection.Evidence{
		{Label: "message", Value: note}}}

	assert.Equal(t, note, missingImageSaid(f))
	assert.Contains(t, plainQuotes(missingImageText(note)),
		"Image "+ref+" does not exist")
}

// Any other pull answer is not a missing tag.
func TestMissingImageNeedsNotFound(t *testing.T) {
	f := detection.Finding{Evidence: []detection.Evidence{
		{Label: detection.EvidencePullError, Value: "Failed to pull " +
			"image \"x:1\": unexpected status: 401 Unauthorized"}}}

	assert.Empty(t, missingImageSaid(f))
}
