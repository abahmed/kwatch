package scenarios

import (
	"sort"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/replay"
)

// alertKey is the identity paging tools deduplicate on.
func alertKey(key, dedup string) string {
	if dedup != "" {
		return dedup
	}
	return key
}

// pagesRaised counts the paging alerts a replay opened: a critical
// message of its own, whose alert was not already open. A roll-up only
// lists incidents and never pages, and a resolve closes its alert.
func pagesRaised(result replay.Result) int {
	open := map[string]bool{}
	pages := 0
	for _, m := range result.Messages {
		key := alertKey(m.Key, m.DedupKey)
		switch {
		case m.Resolved():
			delete(open, key)
		case m.IsPage() && !m.IsSummary() && len(m.Members) == 0 &&
			!open[key]:
			open[key] = true
			pages++
		}
	}
	return pages
}

// pageLimit is the pages a scenario may raise: its MaxPages, or one for
// each outage it labels.
func pageLimit(e expectation) int {
	if e.MaxPages > 0 {
		return e.MaxPages
	}
	return len(e.roots())
}

// memberKeys lists the keys of the members that fail, sorted.
func memberKeys(p incident.Incident) []detection.Key {
	var keys []detection.Key
	for key, f := range p.Members {
		if !f.Advisory {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].Entity.String()+keys[i].Reason <
			keys[j].Entity.String()+keys[j].Reason
	})
	return keys
}

// falseRecoveries counts the resolves that said an incident recovered
// while a failure it explained was still failing in another incident.
// A move to the incident that took its failures over is not one. Nor is
// a failure another live incident now explains with a cause of its own,
// once the root of the incident that resolved recovered (rootRecovered):
// that resolve says the truth about its root.
func falseRecoveries(result replay.Result) int {
	latest := map[string]incident.Incident{}
	told := map[string]map[detection.Key]bool{}
	count := 0
	for _, d := range result.Decisions {
		p := d.Incident
		if told[p.ID] == nil {
			told[p.ID] = map[detection.Key]bool{}
		}
		for _, key := range memberKeys(p) {
			told[p.ID][key] = true
		}
		if d.Action == incident.Resolve && p.SupersededBy == "" &&
			stillFailing(latest, p, told[p.ID]) {
			count++
		}
		latest[p.ID] = p
	}
	return count
}

// stillFailing reports a member of p that another live incident holds
// now, unless that incident states a cause away from p's root and p's
// root recovered.
func stillFailing(
	latest map[string]incident.Incident, p incident.Incident,
	members map[detection.Key]bool,
) bool {
	recovered := rootRecovered(latest, p, members)
	for key := range members {
		for _, o := range holdersOf(latest, p.ID, key) {
			if !recovered || !causedAway(o, p) {
				return true
			}
		}
	}
	return false
}

// rootRecovered reports a resolved incident whose root stopped failing:
// no told failure of the root itself is held by a live incident, and at
// least one told failure is held by none, so it ended instead of moving.
func rootRecovered(
	latest map[string]incident.Incident, p incident.Incident,
	members map[detection.Key]bool,
) bool {
	ended := false
	for key := range members {
		held := len(holdersOf(latest, p.ID, key)) > 0
		if held && key.Entity == p.Root {
			return false
		}
		ended = ended || !held
	}
	return ended
}

// causedAway reports an incident o that states a cause of its own, rooted
// neither at p's root nor at the root of p's cause.
func causedAway(o, p incident.Incident) bool {
	if o.Cause == nil || o.Cause.Root == p.Root {
		return false
	}
	return p.Cause == nil || o.Cause.Root != p.Cause.Root
}

// holdersOf are the live incidents other than id whose failing members
// include key.
func holdersOf(
	latest map[string]incident.Incident, id string, key detection.Key,
) []incident.Incident {
	var out []incident.Incident
	for other, o := range latest {
		if other == id || o.State == incident.Resolved {
			continue
		}
		if f, ok := o.Members[key]; ok && !f.Advisory {
			out = append(out, o)
		}
	}
	return out
}

// leftOpen counts the announced incidents still Open at the end of the
// replay with no member: their failures were folded elsewhere and nobody
// closed them.
func leftOpen(result replay.Result) int {
	count := 0
	for _, p := range result.Incidents {
		if p.State == incident.Open && !p.Announced.IsZero() &&
			len(p.Members) == 0 && p.SupersededBy == "" {
			count++
		}
	}
	return count
}
