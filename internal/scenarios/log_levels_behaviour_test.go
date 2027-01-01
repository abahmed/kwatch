package scenarios

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
)

func scenarioText(t *testing.T, name string) string {
	t.Helper()
	result := replayNamed(t, name)
	require.NotEmpty(t, result.Messages)
	text := ""
	for _, m := range result.Messages {
		text += notification.Text(m) + "\n"
	}
	return text
}

func TestInfoLineIsNeverQuotedAsTheError(t *testing.T) {
	got := scenarioText(t, "oom-info-lines-not-quoted")
	assert.NotContains(t, got, "Sync completed")
}

func TestStackFrameIsNeverQuotedAsTheError(t *testing.T) {
	got := scenarioText(t, "healthy-pods-traced-error-burst")
	assert.Contains(t, got, "AmazonS3Exception: Access Denied")
	assert.NotContains(t, got, "ProcessExceptionAsync")
}
