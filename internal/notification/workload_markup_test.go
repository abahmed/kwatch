package notification

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBackticksInOutputCannotEndTheBlock(t *testing.T) {
	for n := 3; n < 12; n++ {
		in := "a" + strings.Repeat("`", n) + "b"
		for _, d := range []Dialect{SlackDialect(), GoogleChatDialect()} {
			assert.Equal(t, 2, strings.Count(d.Fence(in), "```"), n)
		}
	}
}

func TestGoogleChatShowsLinksInTextAsText(t *testing.T) {
	assert.Equal(t, "see <\u200bhttps://a.example|kwatch>",
		NeutralizeGoogleChatMentions("see <https://a.example|kwatch>"))
	assert.Equal(t, "see <https://a.example>",
		NeutralizeGoogleChatMentions("see <https://a.example>"))
}
