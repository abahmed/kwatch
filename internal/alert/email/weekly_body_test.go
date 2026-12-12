package email

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/notification"
)

func weeklyMessage() notification.Message {
	link := notification.LinkSpan("Open dashboard",
		"https://kwatch.example.com/issues")
	text := func(s string) notification.Block {
		return notification.Block{Spans: []notification.Span{{Text: s}}}
	}
	return notification.Message{
		Key:   notification.WeeklyKeyPrefix + "20251208T090000Z",
		Short: "kwatch weekly summary, prod-eu: 2 opened, 1 resolved",
		Note: "kwatch, prod-eu, Mon 1 Dec to Mon 8 Dec\n" +
			"2 incidents opened, 1 resolved.\n\n" +
			"Open now (1)\napi, FailedScheduling, since Sat 14:03 UTC\n\n" +
			"Open dashboard: https://kwatch.example.com/issues",
		Doc: []notification.Block{
			text("kwatch, prod-eu, Mon 1 Dec to Mon 8 Dec"),
			text("2 incidents opened, 1 resolved."),
			{Kind: notification.Heading,
				Spans: []notification.Span{{Text: "Open now (1)"}}},
			text("api, FailedScheduling, since Sat 14:03 UTC"),
			{Apart: true, Spans: []notification.Span{link}},
		},
	}
}

func goldenMail(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if os.Getenv("UPDATE_GOLDEN") != "" {
		require.NoError(t, os.WriteFile(path, []byte(got), 0o600))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "set UPDATE_GOLDEN=1 to write it")
	assert.Equal(t, string(want), got)
}

func TestWeeklySummaryMailGolden(t *testing.T) {
	text, page := Bodies(weeklyMessage())
	goldenMail(t, "weekly_summary.txt.golden", text)
	goldenMail(t, "weekly_summary.html.golden", page)
}

func TestWeeklySummaryMailHasFooterAndNoImages(t *testing.T) {
	text, page := Bodies(weeklyMessage())
	assert.Contains(t, text, "weeklySummary.enabled: false.")
	assert.Contains(t, page, "Open dashboard</a>")
	assert.NotContains(t, page, "<img")
}
