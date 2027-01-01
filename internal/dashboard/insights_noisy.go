package dashboard

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// "Noisiest this week": the failures that caused the most
// messages in the last week and what to change about each. It only
// reads the incidents kwatch keeps and never changes any setting.
const (
	// noisyMinMessages is how many messages a failure must have caused
	// in the week to be listed at all.
	noisyMinMessages = 3
	// noisyMinPages is how many pages make "paged, then cleared by
	// itself" (every one of them must have cleared by itself).
	noisyMinPages = 2
	// noisyPageClear is how fast a page must clear on its own to count
	// as cleared by itself.
	noisyPageClear = 10 * time.Minute
	// noisyBlip is how fast a failure must clear on its own to count as
	// a blip.
	noisyBlip = 3 * time.Minute
	// noisyMinBlips is how many blips make "told and cleared by itself".
	noisyMinBlips = 3
	// noisyWide is how many different workloads must be noisy on the
	// same reason before the cluster-wide setting is suggested.
	noisyWide = 2
)

// The kinds of noise, in the order they are looked for.
const (
	NoisyPagedSelfCleared = "paged_self_cleared"
	NoisyBlips            = "blips"
	NoisyRecurring        = "recurring"
)

// InsightNoisy is one noisy failure: Messages is how many times
// people were told of it in the last 7 days, Evidence says why it is
// listed, Advice what to change and Setting the YAML to paste into the
// kwatch config (empty when no setting is safe). ID is its latest
// issue.
type InsightNoisy struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Kind     string `json:"kind"`
	Messages int    `json:"messages"`
	Evidence string `json:"evidence"`
	Advice   string `json:"advice"`
	Setting  string `json:"setting,omitempty"`
}

// noisyGroup is what one failing object and failure family caused.
type noisyGroup struct {
	latest   incident.Incident
	family   string
	reason   string
	messages int
	pages    int
	// clean counts the pages that cleared by themselves within
	// noisyPageClear, with no change by a person.
	clean int
	blips int
	acked bool
	// lossy is set when any issue of the group lost traffic or is
	// about something everyone depends on: nothing is suggested then.
	lossy bool
}

// riskFunc says whether an incident lost traffic or has nothing
// serving (incident.Incident.ServiceAtRisk).
type riskFunc func(incident.Incident) bool

// noisyOccurrence is one time a failure opened.
type noisyOccurrence struct {
	opened, resolved time.Time
	told, page       bool
	// own is true when it ended with no change anyone made and no
	// person's change was blamed for it.
	own bool
}

// occurrencesOf lists every time p opened, earlier ones first.
func occurrencesOf(p incident.Incident) []noisyOccurrence {
	var out []noisyOccurrence
	for _, o := range p.History {
		if o.Split {
			// Its failures went on under causes of their own.
			continue
		}
		out = append(out, noisyOccurrence{opened: o.Opened,
			resolved: o.Resolved, told: o.Told(), page: o.Page,
			own: o.Fix == incident.FixNone && o.FixBy == "" &&
				o.FixWhat == "" && o.Trigger == ""})
	}
	cur := noisyOccurrence{opened: p.Opened, told: !p.Untold(),
		page: p.Tier == incident.Page && !p.Untold(),
		own: p.Fix == incident.FixNone &&
			incident.TriggerOf(p.Cause) == ""}
	if p.State == incident.Resolved {
		if closedElsewhere(p) {
			return out
		}
		cur.resolved = p.Resolved
	}
	return append(out, cur)
}

// add counts one occurrence the group's messages came from.
func (g *noisyGroup) add(o noisyOccurrence) {
	if !o.told {
		return
	}
	g.messages++
	took := o.resolved.Sub(o.opened)
	done := !o.resolved.IsZero() && o.own
	if o.page {
		g.pages++
		if done && took <= noisyPageClear {
			g.clean++
		}
		return
	}
	if done && took < noisyBlip {
		g.blips++
	}
}

// criticalRoot reports an object everyone depends on: a failure of it
// is never suggested to be lowered.
func criticalRoot(root inventory.EntityID) bool {
	switch inventory.Kind(strings.ToLower(string(root.Kind))) {
	case kube.KindService, kube.KindIngress, kube.KindEndpointSlice,
		kube.KindNode:
		return true
	}
	return strings.Contains(strings.ToLower(string(root.Kind)), "webhook")
}

// noisyKey names a failing object and failure family.
func noisyKey(p incident.Incident) string {
	r := p.Root
	return string(r.Kind) + "/" + r.Namespace + "/" + r.Name + "/" +
		modeFamily(p)
}

// noisyGroups groups the last week's occurrences of the incidents that
// message people (the digest and quiet tiers are not what is noisy).
func noisyGroups(
	items []incident.Incident, now time.Time, atRisk riskFunc,
	proof ...provenFunc,
) map[string]*noisyGroup {
	proven := pickProof(proof)
	from := now.Add(-trendDays * 24 * time.Hour)
	out := map[string]*noisyGroup{}
	for _, p := range items {
		if p.Tier != incident.Page && p.Tier != incident.Notify {
			continue
		}
		g := out[noisyKey(p)]
		if g == nil {
			g = &noisyGroup{family: modeFamily(p)}
			out[noisyKey(p)] = g
		}
		for _, o := range occurrencesOf(p) {
			if !o.opened.Before(from) {
				o.told = o.told && proven.of(p, o.opened, o.resolved)
				g.add(o)
			}
		}
		g.acked = g.acked || p.Ack != nil
		g.lossy = g.lossy || atRisk(p) || criticalRoot(p.Root)
		if g.latest.ID == "" || p.Opened.After(g.latest.Opened) {
			g.latest = p
		}
	}
	for _, g := range out {
		g.reason = noisyReason(g.latest, g.family)
	}
	return out
}

// widely counts, per reason, the different workloads that were noisy
// on it this week (listed or not; the ones that lost traffic never
// count, nothing is suggested for them).
func widely(groups map[string]*noisyGroup) map[string]int {
	seen := map[string]map[inventory.EntityID]bool{}
	for _, g := range groups {
		if g.messages < noisyMinMessages || g.lossy || g.reason == "" {
			continue
		}
		if seen[g.reason] == nil {
			seen[g.reason] = map[inventory.EntityID]bool{}
		}
		seen[g.reason][g.latest.Root] = true
	}
	out := map[string]int{}
	for r, roots := range seen {
		out[r] = len(roots)
	}
	return out
}

// noisiest lists the loudest failures of the week, worst first: most
// messages, then most pages.
func noisiest(
	items []incident.Incident, now time.Time, red func(string) string,
	atRisk riskFunc, proof ...provenFunc,
) []InsightNoisy {
	groups := noisyGroups(items, now, atRisk, proof...)
	wide := widely(groups)
	var list []*noisyGroup
	for _, g := range groups {
		if g.messages >= noisyMinMessages {
			list = append(list, g)
		}
	}
	slices.SortFunc(list, func(a, b *noisyGroup) int {
		return cmp.Or(cmp.Compare(b.messages, a.messages),
			cmp.Compare(b.pages, a.pages),
			cmp.Compare(noisyKey(a.latest), noisyKey(b.latest)))
	})
	out := make([]InsightNoisy, 0, min(len(list), insightTop))
	for _, g := range list[:min(len(list), insightTop)] {
		out = append(out, g.item(red, wide[g.reason]))
	}
	return out
}

// noisyReason is the reason to name in the config: the failing root's
// own finding, else any finding of the issue, else the first reason of
// the failure family; empty when none is known.
func noisyReason(p incident.Incident, family string) string {
	var own, other []string
	for _, f := range p.Members {
		if f.Reason == "" {
			continue
		}
		if f.Entity == p.Root {
			own = append(own, f.Reason)
		} else {
			other = append(other, f.Reason)
		}
	}
	for _, rs := range [][]string{own, other} {
		if len(rs) > 0 {
			return slices.Min(rs)
		}
	}
	for _, m := range detection.Modes() {
		if string(m.Mode.Family()) == family && len(m.Reasons) > 0 {
			return m.Reasons[0]
		}
	}
	return ""
}
