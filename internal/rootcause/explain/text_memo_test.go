package explain

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestATextIsReadOnce(t *testing.T) {
	var memo textMemo[string, int]
	reads := 0
	read := func(text string) int {
		reads++
		return len(text)
	}
	for range 3 {
		assert.Equal(t, 4, memo.of("line", read))
	}
	assert.Equal(t, 1, reads)
}

func TestATextMemoStaysBounded(t *testing.T) {
	var memo textMemo[string, int]
	for i := range 3 * textMemoMax {
		memo.of(strconv.Itoa(i), func(string) int { return i })
	}
	assert.LessOrEqual(t, len(memo.seen), textMemoMax)
}
