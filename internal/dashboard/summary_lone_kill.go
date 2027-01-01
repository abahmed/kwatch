package dashboard

import (
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
)

// oomFamily is the failure family of a kill by the memory limit.
const oomFamily = "OOMKilled"

// loneKillSymptom words an incident whose one memory kill came alone,
// after a long run: it ran out of memory once. "Keeps running out of
// memory" is for kills that repeat.
var loneKillSymptom = symptom{"ran out of memory once",
	"ran out of memory once"}

// withLoneKill is s, or loneKillSymptom for an out-of-memory incident
// whose failures hold one memory kill and that kill is a lone one
// (incident.LoneMemoryKill, the judgement the messages use too).
func withLoneKill(p incident.Incident, s symptom) symptom {
	if modeFamily(p) != oomFamily {
		return s
	}
	kills, lone := 0, false
	for _, f := range p.Members {
		if f.Advisory || f.Reason != reasons.OOMKilled {
			continue
		}
		kills++
		lone = incident.LoneMemoryKill(f)
	}
	if kills != 1 || !lone {
		return s
	}
	return loneKillSymptom
}
