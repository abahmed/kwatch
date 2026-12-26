package app

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStackOfFindsTheGoroutineAndBoundsIt(t *testing.T) {
	loop := "goroutine 7 [running]:\npipeline.(*Engine).Run(0x1)\n" +
		strings.Repeat("x", stallStackBytes)
	dump := []byte("goroutine 1 [select]:\nmain.main()\n\n" + loop +
		"\n\ngoroutine 9 [chan receive]:\nother()")

	got := string(stackOf(dump, "pipeline.(*Engine).Run("))

	assert.True(t, strings.HasPrefix(got, "goroutine 7 "))
	assert.Len(t, got, stallStackBytes)
	assert.Empty(t, stackOf(dump, "missing("))
}
