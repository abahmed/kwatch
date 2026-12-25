package kube

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestARefusalLoggedAsAWarningIsKept(t *testing.T) {
	refused := `{"error":"dial tcp 10.0.0.1:9555: connect: connection ` +
		`refused","severity":"warning"}`
	w := countErrors([]string{refused}, time.Time{}, "shop")
	assert.NotEmpty(t, w.callFailure)
	assert.True(t, w.callWarned)
	assert.Zero(t, w.errors)

	w = countErrors([]string{refused,
		"level=error msg=\"dial tcp 10.0.0.2:80: i/o timeout\""},
		time.Time{}, "shop")
	assert.False(t, w.callWarned, "an error says more than a warning")

	w = countErrors([]string{"level=warn msg=\"dial tcp 10.0.0.2:80: " +
		"i/o timeout\""}, time.Time{}, "shop")
	assert.Empty(t, w.callFailure)
}

// The quote of a long line keeps the address that could not be reached.
func TestALongCallFailureKeepsTheAddress(t *testing.T) {
	line := "Error: can't access cart storage. The message timed out in " +
		"the backlog attempting to send because no connection became " +
		"available (5000ms) - Last Connection Exception: " +
		"UnableToConnect on cart-db:6379/Interactive, Initializing, " +
		strings.Repeat("state: Connecting, ", 12)
	assert.Contains(t, callFailureIn([]string{line}),
		"UnableToConnect on cart-db:6379")
}
