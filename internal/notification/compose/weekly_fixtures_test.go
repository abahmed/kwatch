package compose

import (
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
)

// weeklyNow is a Monday 09:00 UTC; its window opens Monday 1 December.
var weeklyNow = time.Date(2025, 12, 8, 9, 0, 0, 0, time.UTC)

func dec(day, hour, minute int) time.Time {
	return time.Date(2025, 12, day, hour, minute, 0, 0, time.UTC)
}

func root(name string) inventory.EntityID {
	return inventory.EntityID{Kind: "Deployment", Namespace: "shop",
		Name: name}
}

// repeatedIncident is a problem that opened four times in the window:
// three earlier occurrences and the incident itself.
func repeatedIncident() incident.Incident {
	id := root("checkout")
	fp := incident.FingerprintOf(id, "", "OOMKilled")
	earlier := func(day int, fix incident.Fix, what string) incident.Occurrence {
		return incident.Occurrence{Opened: dec(day, 10, 0),
			Resolved: dec(day, 10, 20), Fix: fix, FixWhat: what,
			Heard: true, Fingerprint: fp, Mode: "OOMKilled"}
	}
	return incident.Incident{
		ID: "inc-checkout", Root: id, Mode: "OOMKilled",
		State: incident.Resolved, Announced: dec(6, 8, 0),
		Opened: dec(6, 8, 0), Resolved: dec(6, 8, 30), Fix: incident.FixNone,
		Problem: "checkout, OOMKilled at the 256Mi limit",
		History: []incident.Occurrence{
			earlier(2, incident.FixChange, "raising the limit"),
			earlier(3, incident.FixChange, "raising the limit"),
			earlier(4, incident.FixChange, "raising the limit"),
		},
	}
}

func rolledBackIncident() incident.Incident {
	id := root("ingest")
	fp := incident.FingerprintOf(id, "", "NotReady")
	return incident.Incident{
		ID: "inc-ingest", Root: id, Mode: "NotReady",
		State: incident.Resolved, Announced: dec(5, 12, 0),
		Opened: dec(5, 12, 0), Resolved: dec(5, 12, 40),
		Fix:     incident.FixRollback,
		Problem: "ingest, readiness probe failing after rollout",
		History: []incident.Occurrence{{Opened: dec(3, 12, 0),
			Resolved: dec(3, 12, 30), Fix: incident.FixRollback,
			Heard: true, Fingerprint: fp, Mode: "NotReady"}},
	}
}

func longestIncident() incident.Incident {
	return incident.Incident{
		ID: "inc-payments", Root: root("payments"),
		Mode: "ImagePullBackOff", State: incident.Resolved,
		Announced: dec(2, 5, 8), Opened: dec(2, 5, 8),
		Resolved: dec(4, 9, 12), Fix: incident.FixChange,
		Problem: "payments, ImagePullBackOff",
	}
}

func openIncident(name, problem string, since time.Time) incident.Incident {
	return incident.Incident{
		ID: "inc-" + name, Root: root(name), State: incident.Open,
		Announced: since, Opened: since, Problem: problem,
	}
}

// busyWeek is the incidents of the golden summary.
func busyWeek() []incident.Incident {
	return []incident.Incident{
		repeatedIncident(), rolledBackIncident(), longestIncident(),
		openIncident("api", "api, FailedScheduling", dec(6, 14, 3)),
		openIncident("worker", "worker, CrashLoopBackOff", dec(7, 2, 40)),
	}
}

func weeklyInput(incidents []incident.Incident) WeeklyInput {
	return WeeklyInput{Now: weeklyNow, Incidents: incidents,
		Channel: "slack"}
}
