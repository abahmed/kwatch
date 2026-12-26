package app

import (
	"time"

	"github.com/abahmed/kwatch/internal/license"
)

const (
	licenseDay = 24 * time.Hour
	// unrenewedAfter is how long the daily renewal may fail before
	// kwatch mentions it anywhere.
	unrenewedAfter = 3 * licenseDay
)

// licenseNotified is what the operator has already been told. It is kept
// in the state file so a restart never repeats a message.
type licenseNotified struct {
	// Watching is true while kwatch watches and no stop was announced.
	// Its key is the one 1.x wrote for an active license, so an older
	// kwatch started on this state announces nothing.
	Watching bool `json:"pro"`
	// Trial14, Trial3 and Grace belong to 1.x. They are carried along
	// for the same reason.
	Trial14 string `json:"trial14,omitempty"`
	Trial3  string `json:"trial3,omitempty"`
	Grace   string `json:"grace,omitempty"`
	// Stopped is why kwatch said it does not watch.
	Stopped string `json:"stopped,omitempty"`
	// The countdowns to a refusal's deadline, to the end of a lease
	// that is not renewed and to the end of the free period.
	Ending    noticeSteps `json:"ending"`
	Unrenewed noticeSteps `json:"unrenewed"`
	Free      noticeSteps `json:"free"`
}

// noticeSteps is how far one countdown was told: the end it counts to,
// as Unix seconds, and the last step sent. Another end starts it over.
type noticeSteps struct {
	End  int64 `json:"end,omitempty"`
	Step int   `json:"step,omitempty"`
}

// advance reports whether step of the countdown to end is still to be
// sent, and records it. Steps that passed while kwatch was down are not
// made up for: one message says the date.
func (n *noticeSteps) advance(end time.Time, step int) bool {
	if n.End != end.Unix() {
		*n = noticeSteps{End: end.Unix()}
	}
	if step <= n.Step {
		return false
	}
	n.Step = step
	return true
}

// licenseNotices decides which messages st calls for and returns the
// updated record. Each is sent once; a start says nothing.
func licenseNotices(
	rec licenseNotified, st license.Status,
) ([]string, licenseNotified) {
	switch {
	case st.State == license.StatePending:
		return nil, rec
	case !st.State.Watching():
		return stoppedNotice(rec, st)
	}
	rec.Watching, rec.Stopped = true, ""
	if st.State == license.StateEnding {
		return endingNotice(rec, st)
	}
	rec.Ending = noticeSteps{}
	return countdownNotices(rec, st)
}

// stoppedNotice says once per reason that kwatch does not watch.
func stoppedNotice(
	rec licenseNotified, st license.Status,
) ([]string, licenseNotified) {
	reason := string(st.State) + ":" + string(st.Verdict)
	if rec.Stopped == reason {
		return nil, rec
	}
	msg := notWatchingMessage(st)
	if rec.Watching && st.State != license.StateNoKey {
		msg = stoppedMessage(st)
	}
	rec.Watching, rec.Stopped = false, reason
	return []string{msg}, rec
}

// endingNotice tells a refused, still watching cluster its last day on
// day 0, 3 and 6 of the notice.
func endingNotice(
	rec licenseNotified, st license.Status,
) ([]string, licenseNotified) {
	days := int(st.At.Sub(st.StopsAt.Add(-license.RefusalNotice)) /
		licenseDay)
	step := 1 + min(max(days, 0)/3, 2)
	if !rec.Ending.advance(st.StopsAt, step) {
		return nil, rec
	}
	return []string{stopsMessage(st, st.StopsAt)}, rec
}

// countdownNotices warns before a lease that is not renewed ends and
// before the free period ends.
func countdownNotices(
	rec licenseNotified, st license.Status,
) ([]string, licenseNotified) {
	var msgs []string
	if unrenewed(st) {
		step := stepBefore(st.LeaseEnds.Sub(st.At), 7, 3)
		if step > 0 && rec.Unrenewed.advance(st.GraceUntil, step) {
			msgs = append(msgs, stopsMessage(st, st.GraceUntil))
		}
	}
	if st.FreeEnds.After(st.At) {
		// The server sends the date about 60 days ahead: say it then.
		step := 1 + stepBefore(st.FreeEnds.Sub(st.At), 14, 3)
		if rec.Free.advance(st.FreeEnds, step) {
			msgs = append(msgs, freeEndsMessage(st.FreeEnds))
		}
	}
	return msgs, rec
}

// stepBefore is 0 with more than first days left, 1 from first and 2
// from second days left.
func stepBefore(left time.Duration, first, second int) int {
	switch {
	case left <= time.Duration(second)*licenseDay:
		return 2
	case left <= time.Duration(first)*licenseDay:
		return 1
	}
	return 0
}

// unrenewed reports a watching license whose daily renewal has failed
// for days.
func unrenewed(st license.Status) bool {
	return (st.State == license.StateActive ||
		st.State == license.StateGrace) &&
		!st.RenewedAt.IsZero() && !st.GraceUntil.IsZero() &&
		st.At.Sub(st.RenewedAt) >= unrenewedAfter
}
