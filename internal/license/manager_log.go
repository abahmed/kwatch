package license

import (
	"errors"
	"strings"

	"k8s.io/klog/v2"
)

// syncOK is the synced outcome of a sync the server accepted.
const syncOK = "ok"

// logSync reports the outcome of a server sync. The first success, and
// the first success after a failure, is logged at the default level with
// the masked license id, plan and expiry; a routine renewal only at
// -v=2. A failure is a warning once per distinct reason. The key is
// never logged. A signed refusal
// has its own line (manager_refused.go).
func (m *Manager) logSync(b Binding, err error) {
	var refused RefusedError
	if errors.As(err, &refused) {
		return
	}
	var limited ErrRateLimited
	isLimited := errors.As(err, &limited)
	m.mu.Lock()
	previous, lease := m.synced, m.lease
	outcome := syncOK
	if isLimited {
		// One outcome for the whole episode: its warning is
		// noteRateLimited's, once, with the time the next check is due.
		outcome = "rate limited"
	} else if err != nil {
		outcome = m.redact(err.Error())
	}
	m.synced = outcome
	m.mu.Unlock()
	if err != nil {
		if outcome != previous && !isLimited {
			klog.Warningf("license check with the license server "+
				"failed: component=license lid=%s reason=%q",
				MaskLID(b.LID), outcome)
		}
		return
	}
	fields := []any{"component", "license", "operation", "sync",
		"lid", MaskLID(b.LID)}
	if l, verr := m.v.VerifyLease(lease, b, m.effective()); verr == nil {
		fields = append(fields,
			"licenseExpires", l.LicenseEnd(),
			"leaseExpires", l.ExpiresAt())
	}
	if previous == syncOK {
		klog.V(2).InfoS("license lease renewed", fields...)
		return
	}
	klog.InfoS("license confirmed by the license server", fields...)
}

// redact removes the license key from text that may echo a request.
func (m *Manager) redact(text string) string {
	if m.cfg.Key == "" {
		return text
	}
	return strings.ReplaceAll(text, m.cfg.Key, "[redacted]")
}

// warnUnusableLocked logs a warning once per distinct reason when the
// status says that kwatch does not watch the cluster because of its key,
// the first status at startup included. Pending (no answer yet) is not
// one of them; logSync says why. It forgets the reason when kwatch
// watches again, so a later stop warns again. The key is never logged.
// The caller holds m.mu.
func (m *Manager) warnUnusableLocked(st Status) {
	if st.State.Watching() {
		m.warned = ""
		return
	}
	if st.State == StatePending || st.State == StateNoKey {
		return
	}
	reason := m.redact(st.Reason)
	marker := string(st.State) + ": " + reason
	if marker == m.warned {
		return
	}
	m.warned = marker
	klog.Warningf("kwatch is not watching this cluster because of its "+
		"license: component=license state=%s lid=%s reason=%q",
		st.State, st.LID, reason)
}
