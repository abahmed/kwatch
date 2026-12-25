package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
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
