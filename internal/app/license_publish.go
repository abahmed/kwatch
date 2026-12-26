package app

import (
	"time"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/license"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/status"
)

// licenseComponent is the license's entry on /health.
const licenseComponent = "license"

// record publishes st to metrics, /health and /status, and logs its line
// when that changed.
func (l *licenseSession) record(st license.Status) {
	l.cur.Store(&st)
	l.reportHealth(st)
	reg := metrics.DefaultRegistry()
	reg.SetLicenseState(string(st.State))
	var expiry int64
	if !st.ExpiresAt.IsZero() {
		expiry = st.ExpiresAt.Unix()
	}
	reg.LicenseExpiry.Store(expiry)
}

// reportHealth publishes the license as the "license" component of
// /health with a bounded reason, and its line, which /readyz answers with
// while kwatch does not watch.
func (l *licenseSession) reportHealth(st license.Status) {
	line := licenseLine(st)
	if watchOverride() {
		line = ""
	}
	if line != l.line && line != "" {
		klog.Warningf("%s: component=license state=%s reason=%q",
			line, st.State, st.Reason)
	}
	l.line = line
	server := l.deps.healthServer
	if server == nil {
		return
	}
	server.SetLicenseLine(line)
	switch {
	case line == "":
		server.SetComponentStatus(licenseComponent, "running", "", true)
	case st.State == license.StatePending:
		server.SetComponentStatus(licenseComponent, "waiting",
			"license_pending", false)
	case unrenewed(st):
		server.SetComponentStatus(licenseComponent, "degraded",
			"license_not_renewed", true)
	default:
		server.SetComponentStatus(licenseComponent, "degraded",
			licenseReasons[st.State], st.State.Watching())
	}
}

// licenseReasons are the /health reasons of the states kwatch stops in,
// or is about to.
var licenseReasons = map[license.State]string{
	license.StateNoKey:   "license_no_key",
	license.StateInvalid: "license_invalid",
	license.StateRefused: "license_refused",
	license.StateEnding:  "license_ending",
	license.StateExpired: "license_expired",
}

// notify sends the messages st calls for. A message is recorded before it
// is sent, so a failed write never repeats it; the record survives
// restarts.
func (l *licenseSession) notify(st license.Status) {
	if l.send == nil || watchOverride() {
		return
	}
	var rec licenseNotified
	if _, err := l.disk.get(stateLicenseNotified, &rec); err != nil {
		klog.ErrorS(err, "read license notices", "component", "license")
		return
	}
	msgs, updated := licenseNotices(rec, st)
	if len(msgs) == 0 && updated == rec {
		return
	}
	if err := l.disk.put(stateLicenseNotified, updated); err != nil {
		klog.ErrorS(err, "record license notices", "component", "license")
		return
	}
	for _, msg := range msgs {
		l.send(msg)
	}
}

// view is the license section of /status.
func (l *licenseSession) view() *status.License {
	st := l.cur.Load()
	if st == nil {
		return nil
	}
	out := &status.License{
		State: string(st.State), LID: st.LID, Reason: st.Reason,
		ExpiresAt: timeOrNil(st.ExpiresAt), StopsAt: timeOrNil(st.StopsAt),
		GraceUntil: timeOrNil(st.GraceUntil),
	}
	if out.ExpiresAt != nil {
		days := max(0, int(st.ExpiresAt.Sub(st.At)/licenseDay))
		out.DaysLeft = &days
	}
	last, next := l.tracker.snapshot()
	out.LastRenew = timeOrNil(last)
	if st.State != license.StateNoKey {
		out.NextAttempt = timeOrNil(next)
	}
	return out
}

func timeOrNil(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}
