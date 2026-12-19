package scenarios

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
)

const (
	stillFailingDay  = 24 * time.Hour
	stillFailingWeek = 7 * stillFailingDay
	stillFailingSpan = 16 * stillFailingDay
)

// stillFailingLog is the only replica of a Deployment crashing on every
// start for span, and nobody fixes it. kwatch hears of a new restart
// every gap.
func stillFailingLog(gap, span time.Duration) replay.Log {
	c := newCluster(scenarioStart, "")
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("shop", "mailer", "registry.example.com/mailer:1", 1)
	c.list(w.objects())
	c.after(5 * time.Minute)
	restarts := int32(1)
	for end := c.now.Add(span); c.now.Before(end); restarts++ {
		pod := w.pod(0, "n1", startedNow, crashLoop(1, "Error",
			"panic: missing key SMTP_HOST", restarts))
		w.setReady(0)
		c.update(pod)
		c.update(w.objects())
		c.after(gap)
	}
	return c.log()
}

// stillFailingNoise checks what a failure nobody fixes may send: one
// notify message to open it, a quiet line a day but never two in 24
// hours, at most one more notify message a week, and never a page. A
// weekly reminder stands in for that day's quiet line, but no day passes
// without either.
func stillFailingNoise(
	result replay.Result, span time.Duration,
) []string {
	var bad []string
	notify, lastLow := 0, time.Time{}
	for i, m := range result.Messages {
		at := result.Times[i]
		if i > 0 && at.Sub(result.Times[i-1]) > stillFailingDay+time.Hour {
			bad = append(bad, fmt.Sprintf("silent for %s before %s",
				at.Sub(result.Times[i-1]), at))
		}
		switch {
		case m.IsPage():
			bad = append(bad, fmt.Sprintf("page at %s", at))
		case m.Status == notification.StatusLow:
			if !lastLow.IsZero() && at.Sub(lastLow) < stillFailingDay {
				bad = append(bad, fmt.Sprintf(
					"quiet lines %s apart", at.Sub(lastLow)))
			}
			lastLow = at
		default:
			notify++
		}
	}
	if most := 1 + int(span/stillFailingWeek); notify > most {
		bad = append(bad, fmt.Sprintf(
			"%d notify messages, at most %d", notify, most))
	}
	if notify == 0 {
		bad = append(bad, "the failure was never told")
	}
	return bad
}

// A failure nobody fixes stays quiet however often kwatch hears of it:
// a daily line and a weekly reminder, not a message per restart.
func TestStillFailingStaysQuiet(t *testing.T) {
	for _, gap := range []time.Duration{
		10 * time.Minute, 36 * time.Minute, 50 * time.Minute,
		2 * time.Hour, 12 * time.Hour,
	} {
		t.Run(gap.String(), func(t *testing.T) {
			result, err := replay.Run(context.Background(),
				stillFailingLog(gap, stillFailingSpan),
				newDependencies(), replay.Options{
					SyncAt: scenarioStart, Tail: time.Hour})
			if err != nil {
				t.Fatal(err)
			}
			for _, problem := range stillFailingNoise(
				result, stillFailingSpan) {
				t.Error(problem)
			}
		})
	}
}
