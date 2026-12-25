package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	noisyLine = "ERROR metrics exporter: push failed, retry 12"
	fatalLine = "FATAL config: key DB_HOST is empty"
)

// usualAfter learns the windows of a workload whose ready pods logged
// line every two minutes for the last span.
func usualAfter(span time.Duration, line string) (
	*UsualLines, inventory.EntityID,
) {
	now := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	model := inventory.NewModel(inventory.Options{})
	u := NewUsualLines(model, func() time.Time { return now })
	pod := inventory.CoreID(KindPod, "shop", "api-1")
	var windows []windowCount
	for at := now.Add(-span); at.Before(now); at = at.Add(logSampleWindow) {
		windows = append(windows, countErrors([]string{line}, at, "shop"))
	}
	u.learn(TopOwner(model, pod), windows)
	return u, ContainerID("shop", "api-1", "app")
}

func TestErrorHealthyPodsWriteIsNotTheCrash(t *testing.T) {
	u, c := usualAfter(30*time.Minute, noisyLine)
	lines := []string{"starting",
		"ERROR metrics exporter: push failed, retry 97", fatalLine}
	assert.Equal(t, fatalLine, FirstErrorLine(u.Unusual(c, lines)))
}

func TestErrorThatBeganJustBeforeTheCrashCounts(t *testing.T) {
	u, c := usualAfter(8*time.Minute, noisyLine)
	lines := []string{noisyLine, fatalLine}
	assert.Equal(t, noisyLine, FirstErrorLine(u.Unusual(c, lines)))
}

func TestOnlyUsualErrorsAreStillQuoted(t *testing.T) {
	u, c := usualAfter(30*time.Minute, noisyLine)
	assert.Equal(t, noisyLine,
		FirstErrorLine(u.Unusual(c, []string{noisyLine})))
	var none *UsualLines
	assert.Equal(t, []string{noisyLine},
		none.Unusual(c, []string{noisyLine}))
}

func TestUsualLinesOfGoneWorkloadsAreForgotten(t *testing.T) {
	u, _ := usualAfter(30*time.Minute, noisyLine)
	u.keep(nil)
	assert.Empty(t, u.seen)
}
