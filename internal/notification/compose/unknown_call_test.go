package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestQuoteSkipsTheWrapperOfALongCallError(t *testing.T) {
	said := "no-such-dir: app path does not exist"
	long := strings.Repeat("Failed to load the target state: ", 12) +
		unknownCall + said
	assert.Equal(t, markQuote(said), quoted(long))

	short := "failed: " + unknownCall + said
	assert.Equal(t, markQuote(short), quoted(short),
		"a message that fits is quoted whole")
	coded := strings.Repeat("Failed to pull: ", 30) +
		"rpc error: code = NotFound desc = " + said
	assert.Contains(t, quoted(coded), "Failed to pull",
		"a code that says something stays")
}
