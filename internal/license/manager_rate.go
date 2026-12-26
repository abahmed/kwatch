package license

import (
	"time"

	"k8s.io/klog/v2"
)

// noteRateLimited records that the license server asked for a pause of
// delay. The first limited answer of an episode is a Warning; the
// retries that follow it are not repeated, and a successful check ends
// the episode.
func (m *Manager) noteRateLimited(delay time.Duration) {
	until := m.cfg.Now().Add(delay)
	m.mu.Lock()
	first := m.rateUntil.IsZero()
	m.rateUntil = until
	m.mu.Unlock()
	if first {
		klog.Warningf("license server rate limited the license check; "+
			"kwatch keeps its current license state until it answers: "+
			"component=license retryAt=%s", until.UTC().Format(time.RFC3339))
	}
}

// rateLimitedLocked is when the rate limit ends, or zero when it has.
func (m *Manager) rateLimitedLocked(now time.Time) time.Time {
	if m.rateUntil.After(now) {
		return m.rateUntil
	}
	return time.Time{}
}
