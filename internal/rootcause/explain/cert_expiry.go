package explain

import (
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

// failedBeforeExpiry reports a pod that began to fail before the
// certificate of secret expired: the expiry came after the failure, so
// it is not why the failure began. A start stamped when kwatch began
// watching says only when kwatch heard of it.
func (v *view) failedBeforeExpiry(secret, effect inventory.EntityID) bool {
	notAfter, ok := v.expiredAt(secret)
	pod, found := v.unitOf(effect)
	if !ok || !found {
		return false
	}
	began := v.unitStart(pod)
	return began.ok && !v.observedAtStart(began.t) &&
		began.t.Before(notAfter.Add(-TemporalSlack))
}

// expiredAt is when the certificate of secret expired: the start of its
// expiry finding.
func (v *view) expiredAt(secret inventory.EntityID) (time.Time, bool) {
	for _, f := range v.s.Findings[secret] {
		if f.Mode.Within(detection.ModeCertExpired) && !f.Since.IsZero() {
			return f.Since, true
		}
	}
	return time.Time{}, false
}
