package license

import (
	"time"

	"k8s.io/klog/v2"
)

// While the server refuses the license the manager asks again often,
// because the cluster may be registered again any minute: every five
// minutes for the first hour, then hourly.
const (
	refusedFastEvery = 5 * time.Minute
	refusedFastFor   = time.Hour
	refusedSlowEvery = time.Hour
)

// refusedDelay returns the delay before the next attempt after a verified
// refusal. It logs once, when the refusals start.
func (m *Manager) refusedDelay() time.Duration {
	now := m.cfg.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failures = 0
	m.rateUntil = time.Time{}
	if m.refusedSince.IsZero() {
		m.refusedSince = now
		klog.Warningf("the license server refused this license; asking "+
			"again until the cluster is registered: component=license "+
			"lid=%s verdict=%s watchingUntil=%s", MaskLID(m.lid),
			m.refusal.Verdict, m.refusal.Until.UTC().Format(time.RFC3339))
	}
	if now.Sub(m.refusedSince) < refusedFastFor {
		return refusedFastEvery
	}
	return refusedSlowEvery
}

// clearRefused ends a streak of refusals and logs that it ended.
func (m *Manager) clearRefused() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refusedSince.IsZero() {
		return
	}
	m.refusedSince = time.Time{}
	klog.InfoS("the license server accepts this license again",
		"component", "license")
}
