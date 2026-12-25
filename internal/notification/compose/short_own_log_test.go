package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/notification"
)

// The one-line form names a cause read from a log, with the line when it
// fits and without it when it does not.
func TestShortNamesTheLoggedCauseWithoutItsLongLine(t *testing.T) {
	cause := sentence{part: partCause, reason: reasonCause,
		text: "Likely cause: a database schema the code does not match " +
			`(log: ` + quoted("relation sales does not exist") + ").",
		cut: "Likely cause: a database schema the code does not match."}
	msg := notification.Message{Marker: "🟠"}
	lead := func(length int) []sentence {
		return []sentence{{part: partLead,
			text: strings.Repeat("a", length)}, cause}
	}

	assert.Contains(t, shortText(msg, lead(60)), "relation sales")
	long := shortText(msg, lead(135))
	assert.True(t, strings.HasSuffix(long, cause.cut), long)
}
