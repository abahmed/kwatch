package compose

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
)

// repeatedOf groups the occurrences that opened in the window by cause
// (the fingerprint: root, trigger, mode) and keeps the ones that opened
// at least twice, most often first, at most weeklyMaxRepeated of them
// plus how many more there are.
func repeatedOf(
	list []occurrenceFact, start, end time.Time,
) []repeatedFact {
	groups := map[string]*repeatedFact{}
	var keys []string
	for _, o := range list {
		if !within(o.opened, start, end) {
			continue
		}
		g := groups[o.key]
		if g == nil {
			g = &repeatedFact{label: o.label, ended: map[string]int{}}
			groups[o.key] = g
			keys = append(keys, o.key)
		}
		g.count++
		g.label = o.label
		if how := endedHow(o); how != "" {
			if g.ended[how] == 0 {
				g.order = append(g.order, how)
			}
			g.ended[how]++
		}
	}
	var out []repeatedFact
	for _, k := range keys {
		if groups[k].count >= 2 {
			out = append(out, *groups[k])
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].label < out[j].label
	})
	return out
}

// endedHow says how an occurrence ended in the words of its fix, or ""
// while it is still open.
func endedHow(o occurrenceFact) string {
	if o.resolved.IsZero() {
		return ""
	}
	switch o.fix {
	case incident.FixRollback:
		return "rolled back"
	case incident.FixNodeReplaced:
		return "node replaced"
	case incident.FixNone:
		return "recovered without change"
	case incident.FixConfig, incident.FixChange:
		if o.fixWhat != "" {
			return "fixed by " + o.fixWhat
		}
		if o.fix == incident.FixConfig {
			return "fixed by a config change"
		}
		return "fixed by a change"
	}
	return ""
}

// longestOf is the occurrence that stayed open longest among those that
// opened or resolved in the window, or that are still open at its end,
// however long ago they opened: a problem open for weeks is the longest
// one. An open one counts until end.
func longestOf(
	list []occurrenceFact, start, end time.Time,
) *longestFact {
	var best *longestFact
	for _, o := range list {
		openAtEnd := o.opened.Before(end) &&
			(o.resolved.IsZero() || !o.resolved.Before(end))
		if !within(o.opened, start, end) &&
			!within(o.resolved, start, end) && !openAtEnd {
			continue
		}
		stop := o.resolved
		if stop.IsZero() {
			stop = end
		}
		d := stop.Sub(o.opened)
		if d <= 0 || (best != nil && d <= best.duration) {
			continue
		}
		best = &longestFact{label: o.label, duration: d,
			resolved: o.resolved, since: o.opened}
	}
	return best
}
