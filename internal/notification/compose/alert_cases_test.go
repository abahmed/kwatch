package compose

import (
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/notification"
)

func firingAlert(name string, minute int) incident.AlertEvidence {
	return incident.AlertEvidence{Fingerprint: "fp-" + name,
		Alertname: name, Severity: "warning", Status: incident.AlertFiring,
		StartsAt: at(minute, 0)}
}

func resolvedAlert(name string, start, end int) incident.AlertEvidence {
	a := firingAlert(name, start)
	a.Status, a.EndsAt = incident.AlertResolved, at(end, 0)
	return a
}

func alertEvent(text string, minute int) incident.Event {
	return incident.Event{At: at(minute, 0), Text: text}
}

// alertOnlyCheckout is an incident an alert opened: no failure of
// kwatch's own, so the alert leads.
func alertOnlyCheckout() incident.Incident {
	root := inventory.CoreID(kube.KindDeployment, "shop", "checkout")
	return incident.Incident{ID: "inc-9", Root: root,
		Tier: incident.Digest, State: incident.Open, Opened: at(5, 0),
		Announced: at(5, 0), Revision: 1, FromAlert: true,
		CauseUnclear: true,
		Alerts:       []incident.AlertEvidence{firingAlert("HighErrorRate", 5)},
	}
}

func alertCases() []goldenCase {
	return []goldenCase{
		{"alert_cause_found", func() notification.Message {
			p := badRollout()
			p.Alerts = []incident.AlertEvidence{
				firingAlert("KubePodCrashLooping", 5)}
			return Writer{}.Write(announce(p), at(6, 0))
		}},
		{"alert_cause_found_multiple", func() notification.Message {
			p := badRollout()
			p.Alerts = []incident.AlertEvidence{
				firingAlert("KubePodCrashLooping", 5),
				firingAlert("KubeDeploymentReplicasMismatch", 5),
				firingAlert("HighErrorRate", 6),
				firingAlert("PodNotReady", 6)}
			return Writer{}.Write(announce(p), at(7, 0))
		}},
		{"alert_joined_update", func() notification.Message {
			p := badRollout()
			p.Alerts = []incident.AlertEvidence{
				firingAlert("KubePodCrashLooping", 8)}
			p.Timeline = []incident.Event{alertEvent(
				"Alertmanager alert KubePodCrashLooping fired", 8)}
			d := incident.Decision{Action: incident.Update, Incident: p,
				Reason: incident.ReasonMaterialChange}
			return Writer{}.Write(d, at(9, 0))
		}},
		{"alert_cause_not_clear", func() notification.Message {
			return Writer{}.Write(announce(alertOnlyCheckout()), at(6, 0))
		}},
		{"alert_resolved", func() notification.Message {
			p := alertOnlyCheckout()
			p.State, p.Resolved, p.Revision = incident.Resolved, at(41, 0), 2
			p.Alerts = []incident.AlertEvidence{
				resolvedAlert("HighErrorRate", 5, 41)}
			d := incident.Decision{Action: incident.Resolve, Incident: p}
			return Writer{}.Write(d, at(42, 0))
		}},
		{"alert_resolved_by_kwatch", func() notification.Message {
			p := badRollout()
			p.Tier = incident.Notify
			p.State, p.Resolved, p.Revision = incident.Resolved, at(40, 0), 2
			p.Alerts = []incident.AlertEvidence{
				resolvedAlert("KubePodCrashLooping", 5, 40)}
			d := incident.Decision{Action: incident.Resolve, Incident: p}
			return Writer{}.Write(d, at(42, 0))
		}},
		{"alert_resolved_cause_remains", func() notification.Message {
			p := badRollout()
			p.Alerts = []incident.AlertEvidence{
				resolvedAlert("KubePodCrashLooping", 5, 20)}
			p.Timeline = []incident.Event{alertEvent(
				"Alertmanager alert KubePodCrashLooping resolved", 20)}
			d := incident.Decision{Action: incident.Update, Incident: p,
				Reason: incident.ReasonMaterialChange}
			return Writer{}.Write(d, at(21, 0))
		}},
	}
}
