package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
)

// heldBackWords say, in the lead of a resolve, what held the incident
// back after people were told about it, so a thread that went quiet
// does not end on an unexplained recovery: "(it was silenced at 14:10
// UTC)", "(it was under maintenance at 14:10 UTC)" or "(it was
// acknowledged: "looking into it")". Empty when nothing held it.
func heldBackWords(h *incident.HeldBack) string {
	if h == nil {
		return ""
	}
	at := ""
	if !h.Since.IsZero() {
		at = " at " + clock(h.Since)
	}
	switch h.Why {
	case incident.HeldSilenced:
		return "(it was silenced" + at + ")"
	case incident.HeldMaintenance:
		return "(it was under maintenance" + at + ")"
	case incident.HeldAcknowledged:
		if h.Note != "" {
			return "(it was acknowledged: " + quoted(h.Note) + ")"
		}
		return "(it was acknowledged)"
	}
	return ""
}

// withHeldBack puts the words before the final full stop of a lead.
func withHeldBack(lead string, h *incident.HeldBack) string {
	words := heldBackWords(h)
	if words == "" {
		return lead
	}
	return strings.TrimSuffix(lead, ".") + " " + words + "."
}
