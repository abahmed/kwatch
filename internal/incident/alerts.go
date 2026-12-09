package incident

import (
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// AlertEvidence is one Alertmanager alert attached to an incident. The
// text is redacted and bounded before it gets here.
type AlertEvidence struct {
	Fingerprint   string
	Alertname     string
	Severity      string
	Status        string
	Summary       string
	GeneratorHost string
	StartsAt      time.Time
	EndsAt        time.Time
}

// Alert statuses and timeline wording. The timeline entries start with
// AlertEventPrefix so a message writer can tell them from findings.
const (
	AlertFiring      = "firing"
	AlertResolved    = "resolved"
	AlertEventPrefix = "Alertmanager alert "
	// AlertReason names the member an alert-opened incident holds
	// while one of its alerts fires. No detector raises it.
	AlertReason = "Alertmanager.Alert"
	// maxAlerts bounds the alerts kept per incident.
	maxAlerts = 50
)

// Sources of an incident.
const (
	SourceDetected     = "detected"
	SourceAlertmanager = "alertmanager"
	SourceBoth         = "both"
)

// Source says who found the incident: kwatch, an Alertmanager alert, or
// both.
func (p Incident) Source() string {
	switch {
	case len(p.Alerts) == 0:
		return SourceDetected
	case p.FromAlert && !p.hasDetectedMember():
		return SourceAlertmanager
	}
	return SourceBoth
}

// hasDetectedMember reports a member a detector raised.
func (p Incident) hasDetectedMember() bool {
	for key := range p.Members {
		if key.Reason != AlertReason {
			return true
		}
	}
	return false
}

// AlertOnly reports an incident that exists because of an alert and has
// no failure of kwatch's own.
func (p Incident) AlertOnly() bool {
	return p.FromAlert && len(p.Alerts) > 0 && !p.hasDetectedMember()
}

// FiringAlerts counts the alerts still firing.
func (p Incident) FiringAlerts() int {
	n := 0
	for _, a := range p.Alerts {
		if a.Status != AlertResolved {
			n++
		}
	}
	return n
}

// covers reports whether the incident is about any entity of chain.
func (p *Incident) covers(chain []inventory.EntityID) bool {
	for _, id := range chain {
		if p.Root == id {
			return true
		}
		for key := range p.Members {
			if key.Entity == id {
				return true
			}
		}
		for _, affected := range p.Impact {
			if affected == id {
				return true
			}
		}
	}
	return false
}

// AttachAlert adds the alert as evidence to the live incident that
// covers chain. first is true when it is the first alert the incident
// holds; found is false when no incident covers chain.
func (m *Manager) AttachAlert(
	ev AlertEvidence, chain []inventory.EntityID, now time.Time,
) (id string, first, found bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ids := make([]string, 0, len(m.incidents))
	for id, p := range m.incidents {
		if p.State != Resolved && p.covers(chain) {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return "", false, false
	}
	sort.Strings(ids)
	p := m.incidents[ids[0]]
	first = len(p.Alerts) == 0
	p.putAlert(ev, now)
	m.changed[p.ID] = true
	return p.ID, first, true
}

// putAlert adds or updates the alert and notes it on the timeline when
// it is new or its status changed.
func (p *Incident) putAlert(ev AlertEvidence, now time.Time) {
	for i, a := range p.Alerts {
		if a.Fingerprint != ev.Fingerprint {
			continue
		}
		if a.Status != ev.Status {
			p.note(now, alertEvent(ev))
		}
		p.Alerts[i] = ev
		return
	}
	p.note(now, alertEvent(ev))
	p.Alerts = append(p.Alerts, ev)
	if over := len(p.Alerts) - maxAlerts; over > 0 {
		p.Alerts = append([]AlertEvidence(nil), p.Alerts[over:]...)
	}
}

func alertEvent(ev AlertEvidence) string {
	verb := " fired"
	if ev.Status == AlertResolved {
		verb = " resolved"
	}
	return AlertEventPrefix + ev.Alertname + verb
}

// AlertOpen describes an incident opened from an alert.
type AlertOpen struct {
	Root  inventory.EntityID
	Alert AlertEvidence
	// Cause is the cause the on-demand investigation found; nil when
	// the incident opens because kwatch sees a failure whose cause is
	// below the floor.
	Cause *rootcause.CauseRecord
	// Checked lists the upstream kinds found healthy and unchanged.
	Checked []string
}

// OpenFromAlert opens an incident rooted on o.Root, marked as coming
// from an alert, and skips settling: the alert is the signal. It returns
// the incident's ID, or "" when the manager refused to open one.
func (m *Manager) OpenFromAlert(o AlertOpen, now time.Time) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	sev := detection.Info
	if o.Cause != nil {
		sev = detection.Warning
	}
	f := detection.Finding{Entity: o.Root, Reason: AlertReason,
		Severity: sev, Health: detection.Failing, Mode: "Alert",
		Since:   o.Alert.StartsAt,
		Summary: "Prometheus alert " + o.Alert.Alertname + " is firing"}
	m.attach(now, f, placement{root: o.Root, cause: o.Cause,
		checked: o.Checked, unclear: o.Cause == nil})
	p := m.incidents[m.byMember[f.Key()]]
	if p == nil {
		return ""
	}
	p.FromAlert = true
	p.putAlert(o.Alert, now)
	if p.State == Settling {
		p.Opened = now.Add(-m.settleFor(p))
	}
	m.changed[p.ID] = true
	m.tierAlertIncident(p, now)
	return p.ID
}

// tierAlertIncident gives an alert-opened incident its tier now: the
// open does not wait for the next Apply, so the first Tick announces it.
func (m *Manager) tierAlertIncident(p *Incident, now time.Time) {
	was := p.Tier
	base, why := tierWhy(p)
	computed := m.override.apply(p, base)
	p.Tier = computed
	p.noteLevel(m.levelFor(p, base, why, computed))
	m.tierChanged(p, was, now, "alert")
}

// ResolveAlert marks the alert resolved on its incident. When it was the
// last firing alert of an alert-opened incident, the incident's own
// member goes, and the normal hold and resolve follow. A resolved alert
// never closes an incident while kwatch still sees a failure.
func (m *Manager) ResolveAlert(
	fingerprint string, endsAt, now time.Time,
) (id string, found bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.incidents {
		for _, a := range p.Alerts {
			if a.Fingerprint != fingerprint || p.State == Resolved {
				continue
			}
			a.Status, a.EndsAt = AlertResolved, endsAt
			p.putAlert(a, now)
			if p.FromAlert && p.FiringAlerts() == 0 {
				m.dropAlertMember(p, now)
			}
			m.changed[p.ID] = true
			return p.ID, true
		}
	}
	return "", false
}

func (m *Manager) dropAlertMember(p *Incident, now time.Time) {
	for key, f := range p.Members {
		if key.Reason == AlertReason {
			m.detach(now, f, false)
		}
	}
}

// AlertNames joins the alertnames of alerts.
func AlertNames(alerts []AlertEvidence) string {
	names := make([]string, 0, len(alerts))
	for _, a := range alerts {
		names = append(names, a.Alertname)
	}
	return strings.Join(names, ", ")
}
