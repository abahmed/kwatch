package scenarios

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/replay"
)

// eventClaim reads an unusual event count that a message dates.
var eventClaim = regexp.MustCompile(`Kubernetes reported (\w+) (\d+) ` +
	`times between (\d\d:\d\d) and (\d\d:\d\d) UTC`)

// TestUnusualEventCountsHoldWhenSent: a message, a digest included,
// may go out up to half an hour after the finding was raised. The count
// it quotes is dated, and never more than the log shows between those
// times, so it stays true whenever it is sent.
func TestUnusualEventCountsHoldWhenSent(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"unusual-event-recurs",
		"custom-controller-failed-events", "pvc-volume-health-inaccessible",
		"node-conntrack-table-full"} {
		log, _, result := replayScenario(t, labelledDir, name)
		for i, m := range result.Messages {
			if strings.Contains(m.Note, "times in the last quarter hour") {
				t.Errorf("%s message %d: an undated window: %s",
					name, i, m.Note)
			}
			for _, c := range eventClaim.FindAllStringSubmatch(m.Note, -1) {
				from, to := claimSpan(log.Start, c)
				said, _ := strconv.Atoi(c[2])
				if seen := occurrencesIn(log, c[1], from, to); said > seen {
					t.Errorf("%s message %d says %s %d times, the log "+
						"shows %d then: %s", name, i, c[1], said, seen,
						m.Note)
				}
			}
		}
	}
}

// claimSpan is the span of minutes a claim dates, on the log's day.
func claimSpan(day time.Time, c []string) (time.Time, time.Time) {
	at := func(clock string) time.Time {
		parsed, _ := time.Parse("15:04", clock)
		y, mo, d := day.UTC().Date()
		return time.Date(y, mo, d, parsed.Hour(), parsed.Minute(), 0, 0,
			time.UTC)
	}
	return at(c[3]), at(c[4]).Add(time.Minute)
}

// occurrencesIn counts the occurrences of reason the log shows from
// from until to: each sighting is one, and a count that rose since a
// sighting inside the span adds what it rose by.
func occurrencesIn(log replay.Log, reason string, from, to time.Time) int {
	last := map[string]int{}
	lastAt := map[string]time.Time{}
	total := 0
	for _, e := range log.Entries {
		note := e.Observation.Note
		if note.Reason != reason || !note.Warning {
			continue
		}
		key := e.Observation.Entity.String() + "/" + note.Origin
		at := note.At
		if !at.Before(from) && at.Before(to) {
			added := 1
			if prev, ok := last[key]; ok && note.Count > prev &&
				!lastAt[key].Before(from) {
				added = note.Count - prev
			}
			total += added
		}
		last[key], lastAt[key] = note.Count, at
	}
	return total
}
