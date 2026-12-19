package compose

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/notification"
)

// marker is the one status emoji for an incident's tier.
func marker(p incident.Incident) string {
	switch p.Tier {
	case incident.Page:
		return notification.MarkerPage
	case incident.Notify:
		return notification.MarkerNotify
	default:
		return notification.MarkerLow
	}
}
