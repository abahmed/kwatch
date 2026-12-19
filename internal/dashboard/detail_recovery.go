package dashboard

import "github.com/abahmed/kwatch/internal/incident"

// recoveryOf is whether p stayed healthy for incident.ConfirmWindow
// after it recovered. Nil until it has.
func recoveryOf(p incident.Incident) *RecoveryInfo {
	if !p.Recovery.Confirmed() {
		return nil
	}
	return &RecoveryInfo{ConfirmedAt: p.Recovery.ConfirmedAt,
		ConfirmMinutes: int(incident.ConfirmWindow.Minutes())}
}
