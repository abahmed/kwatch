package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/license"
)

type noticeLog struct{ msgs []string }

func (n *noticeLog) send(m string) { n.msgs = append(n.msgs, m) }

// noticeSession is a license session over a shared state file, as a new
// process would create it.
func noticeSession(d diskState, log *noticeLog) *licenseSession {
	return &licenseSession{disk: d, send: log.send}
}

var noticeDay = time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC)

// tellDays runs every sixth hour of days through a session that restarts
// each time, and returns the day each message went out.
func tellDays(
	t *testing.T, days int, at func(now time.Time) license.Status,
) (sent []int, log *noticeLog) {
	t.Helper()
	disk := diskState{store: openTestStore(t)}
	log = &noticeLog{}
	for h := 0; h < days*24; h += 6 {
		st := at(noticeDay.Add(time.Duration(h) * time.Hour))
		noticeSession(disk, log).notify(st)
		for len(sent) < len(log.msgs) {
			sent = append(sent, h/24)
		}
	}
	return sent, log
}

func activeAt(now time.Time) license.Status {
	return license.Status{State: license.StateActive, At: now,
		RenewedAt: now, LeaseEnds: now.Add(60 * licenseDay),
		GraceUntil: now.Add(64 * licenseDay)}
}

func TestLicenseNoticesAWorkingLicenseSaysNothing(t *testing.T) {
	sent, _ := tellDays(t, 30, activeAt)
	require.Empty(t, sent)
	sent, _ = tellDays(t, 30, func(now time.Time) license.Status {
		return license.Status{State: license.StatePending, At: now}
	})
	require.Empty(t, sent, "no answer yet is not a message")
}

func TestLicenseNoticesSayOnceThatNothingIsWatched(t *testing.T) {
	cases := map[string]struct {
		st   license.Status
		want string
	}{
		"no key": {license.Status{State: license.StateNoKey},
			"from 2.0 it needs a license key, free during early access. " +
				"Run the installer or get one at app.kwatch.dev."},
		"refused": {license.Status{State: license.StateRefused,
			Verdict: license.VerdictOtherAccount},
			"this cluster is registered to another account. Ask them " +
				"to release it at app.kwatch.dev."},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sent, log := tellDays(t, 10, func(now time.Time) license.Status {
				tc.st.At = now
				return tc.st
			})
			require.Equal(t, []int{0}, sent)
			require.Equal(t, "🟠 kwatch is not watching this cluster: "+
				tc.want, log.msgs[0])
		})
	}
}

// A refused cluster hears it on day 0, 3 and 6, and when it stops.
func TestLicenseNoticesCountDownARefusal(t *testing.T) {
	stops := noticeDay.Add(license.RefusalNotice)
	sent, log := tellDays(t, 12, func(now time.Time) license.Status {
		st := activeAt(now)
		st.State, st.Verdict = license.StateEnding, license.VerdictReleased
		st.StopsAt = stops
		if !now.Before(stops) {
			st.State = license.StateRefused
		}
		return st
	})
	require.Equal(t, []int{0, 3, 6, 7}, sent)
	for _, msg := range log.msgs[:3] {
		require.Equal(t, "🟠 kwatch stops watching this cluster on "+
			"15 March: this cluster was released from its account. Run "+
			"the installer to register it again.", msg)
	}
	require.Equal(t, "🟠 kwatch stopped watching this cluster: this "+
		"cluster was released from its account. Run the installer to "+
		"register it again.", log.msgs[3])
}

// A lease of 60 days that is never renewed warns 7 and 3 days before it
// ends, with the day kwatch really stops.
func TestLicenseNoticesWarnBeforeAnUnrenewedLeaseEnds(t *testing.T) {
	ends := noticeDay.Add(60 * licenseDay)
	sent, log := tellDays(t, 70, func(now time.Time) license.Status {
		st := activeAt(now)
		st.RenewedAt, st.LeaseEnds = noticeDay, ends
		st.GraceUntil = ends.Add(license.Grace)
		switch {
		case !now.Before(st.GraceUntil):
			st.State = license.StateExpired
		case !now.Before(ends):
			st.State = license.StateGrace
		}
		return st
	})
	require.Equal(t, []int{53, 57, 64}, sent)
	require.Equal(t, "🟠 kwatch stops watching this cluster on 11 May: "+
		"it cannot reach api.kwatch.dev. Allow port 443, or set "+
		"app.proxyURL.", log.msgs[0])
	require.True(t, strings.HasPrefix(log.msgs[2],
		"🟠 kwatch stopped watching this cluster: it cannot reach"))
}

// Today's leases of 3 days are renewed daily. One that is about to end
// although it was renewed lately is in order.
func TestLicenseNoticesIgnoreAShortLeaseThatIsRenewed(t *testing.T) {
	sent, _ := tellDays(t, 20, func(now time.Time) license.Status {
		st := activeAt(now)
		st.RenewedAt = now.Add(-2 * licenseDay)
		st.LeaseEnds = now.Add(licenseDay)
		return st
	})
	require.Empty(t, sent)
}

// Only the signed date says that the free period ends: when it is first
// seen, then 14 and 3 days before. A moved date starts over; a date that
// is taken back says nothing.
func TestLicenseNoticesFollowTheFreePeriodsEnd(t *testing.T) {
	ends := noticeDay.Add(60 * licenseDay)
	sent, log := tellDays(t, 60, func(now time.Time) license.Status {
		st := activeAt(now)
		st.FreeEnds = ends
		return st
	})
	require.Equal(t, []int{0, 46, 57}, sent)
	require.Equal(t, "🟡 kwatch is free on this cluster until 7 May. To "+
		"keep it after that: $9 per month at app.kwatch.dev.", log.msgs[0])

	sent, log = tellDays(t, 60, func(now time.Time) license.Status {
		st := activeAt(now)
		if now.Before(noticeDay.Add(10 * licenseDay)) {
			st.FreeEnds = ends
		} else if !now.Before(noticeDay.Add(50 * licenseDay)) {
			st.FreeEnds = ends.Add(60 * licenseDay)
		}
		return st
	})
	require.Equal(t, []int{0, 50}, sent)
	require.Contains(t, log.msgs[1], "until 6 July")
}

// 1.x reads this record. For it, watching is "pro": it then announces
// nothing, and what it had already said stays recorded.
func TestLicenseNoticesKeepTheRecordOneXWrote(t *testing.T) {
	disk := diskState{store: openTestStore(t)}
	require.NoError(t, disk.put(stateLicenseNotified, map[string]any{
		"pro": true, "trial14": "lic_a", "trial3": "lic_a",
		"grace": "123", "disabled": "x"}))
	log := &noticeLog{}
	st := activeAt(noticeDay)
	st.FreeEnds = noticeDay.Add(60 * licenseDay)

	noticeSession(disk, log).notify(st)

	require.Len(t, log.msgs, 1)
	var raw map[string]json.RawMessage
	_, err := disk.get(stateLicenseNotified, &raw)
	require.NoError(t, err)
	for key, want := range map[string]string{"pro": `true`,
		"trial14": `"lic_a"`, "trial3": `"lic_a"`, "grace": `"123"`} {
		require.JSONEq(t, want, string(raw[key]), key)
	}
}
