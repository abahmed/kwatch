package slack

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCodeSectionStaysOneBlockWhateverTheOutput(t *testing.T) {
	for n := 3; n < 12; n++ {
		got := codeSection("a" + strings.Repeat("`", n) + "b").Text.Text
		assert.Equal(t, 2, strings.Count(got, "```"), "%d backticks", n)
	}
}
