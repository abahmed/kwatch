package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxNamed bounds how many affected names one sentence lists.
const maxNamed = 3

// impactSentences say who else is affected: "service cart can't serve
// traffic." and "Affected: checkout." The public addresses an Ingress or
// route named there publishes follow it ("…, so users of
// shop.example.com are affected") unless reachSentences already names
// them, so the "Serves" line need not name that Ingress again.
func impactSentences(f caseFacts) []sentence {
	if f.p.Cause == nil && f.ok &&
		f.lead.Reason == reasons.ServiceAddressWrong {
		// Its pods run and answer: only that call cannot work.
		return nil
	}
	subject := leadSubject(f)
	traffic, workloads := impactGroups(f, subject)
	out, traffic := impactWhySentences(f, subject, traffic)
	traffic, serving := splitServing(f, traffic)
	if len(serving) > 0 && !f.p.PreviousServes {
		out = append(out, sentence{part: partConsequence, weight: 1,
			text: upperFirst(nameList(subject, serving)) + " still " +
				verb(len(serving), "serves", "serve") +
				" from other pods."})
	}
	if len(traffic) > 0 {
		text := upperFirst(nameList(subject, traffic)) +
			" can't serve traffic"
		if served := servedBy(f, traffic); len(served) > 0 &&
			len(reachSentences(f)) == 0 {
			text += ", so users of " + reachList(served) + " are affected"
		}
		out = append(out, sentence{part: partConsequence, weight: 1,
			text: text + "."})
	}
	if len(workloads) > 0 {
		// The first word is a workload's own name: it keeps its case.
		text := "Affected: " + nameList(subject, workloads)
		if lost, _ := splitServing(f, workloads); len(lost) == 0 {
			text += "; the pods it already has still serve"
			if len(workloads) > 1 {
				text = strings.Replace(text, "it already has",
					"they already have", 1)
			}
		}
		out = append(out, sentence{part: partConsequence, keepCase: true,
			text: text + "."})
	}
	return out
}

// splitServing separates what still answers from healthy pods
// (incident.Incident.Serving) from what can't serve traffic.
func splitServing(
	f caseFacts, traffic []inventory.EntityID,
) (lost, serving []inventory.EntityID) {
	for _, id := range traffic {
		if slices.Contains(f.p.Serving, id) {
			serving = append(serving, id)
		} else {
			lost = append(lost, id)
		}
	}
	return lost, serving
}

// servedBy are the public addresses that one of ids publishes.
func servedBy(f caseFacts, ids []inventory.EntityID) []incident.Reach {
	var out []incident.Reach
	for _, r := range f.reach {
		if slices.Contains(ids, r.Source) {
			out = append(out, r)
		}
	}
	return out
}

// impactGroups splits the incident's impact into the Services and
// Ingresses that can't serve traffic and the workloads affected,
// leaving out the subject, the root and what the lead already names.
func impactGroups(
	f caseFacts, subject inventory.EntityID,
) (traffic, workloads []inventory.EntityID) {
	for _, id := range f.p.Impact {
		switch {
		case id == subject || id == f.p.Root:
		case id.Kind != kube.KindService && id.Kind != kube.KindIngress &&
			!incident.IsWorkload(id.Kind):
			// A pod or container: one incident can hold thousands.
		case onlyFailsRequests(f, id):
			// It serves; the gateway sentence says what it answers.
		case f.ok && strings.Contains(f.lead.Summary, " "+id.Name+" "):
			// The lead already names it ("no ready pods behind
			// service policy-webhook").
		case id.Kind == kube.KindService || id.Kind == kube.KindIngress:
			traffic = append(traffic, id)
		case incident.IsWorkload(id.Kind):
			workloads = append(workloads, id)
		}
	}
	return traffic, withoutOwnServices(workloads, traffic)
}

// withoutOwnServices drops the workloads whose own Service is among the
// ones that cannot serve traffic: "services pool and storage can't
// serve traffic" already says that pool and storage are affected.
func withoutOwnServices(
	workloads, traffic []inventory.EntityID,
) []inventory.EntityID {
	named := map[string]bool{}
	for _, id := range traffic {
		named[id.Namespace+"/"+id.Name] = true
	}
	var out []inventory.EntityID
	for _, id := range workloads {
		if !named[id.Namespace+"/"+id.Name] {
			out = append(out, id)
		}
	}
	return out
}

// nameList names entities relative to home. When they all live in one
// other namespace it is said once ("api and service-a in shop"), and so is a
// kind they share ("pods a and b"). When they live in several, every
// group says its own namespace, the lead's included, and the groups are
// told apart by semicolons: "a in service-c; b and c in media".
func nameList(home inventory.EntityID, ids []inventory.EntityID) string {
	if _, shared := sharedNamespace(ids); !shared {
		groups := byNamespace(limitIDs(ids, maxNamed))
		names := make([]string, 0, len(groups)+1)
		for _, group := range groups {
			// limitIDs already capped the names: say all of a group.
			names = append(names, nameGroup(group, group[0].Namespace,
				len(group)))
		}
		if rest := len(ids) - maxNamed; rest > 0 {
			names = append(names, "and "+plural(rest, "other"))
		}
		return strings.Join(names, "; ")
	}
	place := ""
	if namespace := ids[0].Namespace; namespace != home.Namespace {
		place = namespace
	}
	return nameGroup(ids, place, maxNamed)
}

// nameGroup names entities that share a namespace, saying it once at
// the end when place is not empty, and at most "most" of them by name.
// Entities of one plain kind say the kind once: "ingresses a, b and c",
// and a mixed list says each kind once: "ingresses a, b, c and 7
// others, and eight services".
func nameGroup(ids []inventory.EntityID, place string, most int) string {
	if place != "" {
		place = " in " + place
	}
	groups := byKind(ids)
	texts := make([]string, 0, len(groups))
	nested := false
	for _, group := range groups {
		shown := min(most, len(group))
		most -= shown
		text := kindGroup(group, shown)
		nested = nested || strings.Contains(text, " and ")
		texts = append(texts, text)
	}
	if len(texts) < 2 || !nested {
		return joinAnd(texts, len(texts)) + place
	}
	// A group that has its own "and" needs a comma before the last
	// group, or the list would read as one.
	last := len(texts) - 1
	return strings.Join(texts[:last], ", ") + ", and " + texts[last] +
		place
}

// kindGroup names one group of byKind, the first shown by name: "service
// a", "ingresses a, b and 3 others", or "eight services" when none is
// shown.
func kindGroup(group []inventory.EntityID, shown int) string {
	kind, plain := sharedKind(group)
	if !plain {
		names := make([]string, 0, len(group))
		for _, id := range group {
			names = append(names, shortName(id))
		}
		return joinAnd(names, max(shown, 1))
	}
	if len(group) == 1 {
		return shortName(group[0])
	}
	if shown == 0 {
		return numberWord(len(group)) + " " + pluralWord(kindWord(kind))
	}
	names := make([]string, 0, len(group))
	for _, id := range group {
		names = append(names, id.Name)
	}
	return pluralWord(kindWord(kind)) + " " + joinAnd(names, shown)
}

// byKind groups ids by plain kind, in the order kinds first appear.
// Workloads, containers and named singletons are named by their own
// names and share one group.
func byKind(ids []inventory.EntityID) [][]inventory.EntityID {
	index := map[inventory.Kind]int{}
	var groups [][]inventory.EntityID
	for _, id := range ids {
		kind := id.Kind
		if _, plain := sharedKind([]inventory.EntityID{id}); !plain {
			kind = ""
		}
		i, ok := index[kind]
		if !ok {
			i = len(groups)
			index[kind] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], id)
	}
	return groups
}

// sharedKind reports the kind of ids when they are all the same plain
// kind, which a list can say once.
func sharedKind(ids []inventory.EntityID) (inventory.Kind, bool) {
	kind := ids[0].Kind
	if incident.IsWorkload(kind) || kind == kube.KindContainer {
		return "", false
	}
	for _, id := range ids {
		if id.Kind != kind {
			return "", false
		}
	}
	return kind, true
}

// byNamespace groups ids by namespace, in the order namespaces first
// appear.
func byNamespace(ids []inventory.EntityID) [][]inventory.EntityID {
	index := map[string]int{}
	var groups [][]inventory.EntityID
	for _, id := range ids {
		i, ok := index[id.Namespace]
		if !ok {
			i = len(groups)
			index[id.Namespace] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], id)
	}
	return groups
}

func limitIDs(ids []inventory.EntityID, n int) []inventory.EntityID {
	if len(ids) > n {
		return ids[:n]
	}
	return ids
}

// sharedNamespace reports the namespace of ids when they all share one.
func sharedNamespace(ids []inventory.EntityID) (string, bool) {
	for _, id := range ids {
		if id.Namespace != ids[0].Namespace {
			return "", false
		}
	}
	return ids[0].Namespace, true
}

func verb(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// unverifiedSentences name what kwatch could not check. A workload
// that never worked and whose crash log says why it stopped is already
// explained: what kwatch cannot see does not leave it open.
func unverifiedSentences(f caseFacts) []sentence {
	var out []sentence
	if line := staleLine(f.p.Unverified); line != "" {
		out = append(out, sentence{part: partUnverified, text: line})
	}
	line := unverifiedLine(f.p.Unverified)
	if line == "" || neverWorked(f) && crashLogExplains(f) {
		return out
	}
	return append(out, sentence{part: partUnverified, text: line})
}

// recurrenceSentences say that this has happened before, or keeps
// coming back.
func recurrenceSentences(f caseFacts) []sentence {
	if every, times, ok := incident.Rhythm(f.p, f.now); ok {
		return []sentence{{part: partRecurrence, text: "It fails every " +
			humanDuration(every) + " or so; this is the " +
			ordinalWord(times) + " time in a day."}}
	}
	if cycles := len(f.p.Cycles); cycles > 1 {
		return []sentence{{part: partRecurrence, text: "It has recovered " +
			"and failed again " + plural(cycles, "time") + " recently."}}
	}
	// The 30-day line (history_line.go) already says it came back, and
	// how it ended; the week line would repeat it.
	if historySentences(f) != nil {
		return nil
	}
	// This message is one time; earlier times count only when people
	// heard about them, at its root.
	times := weekTimes(f.p, f.now)
	trigger, shared := incident.TriggerOf(f.p.Cause), true
	for _, o := range f.p.History {
		if o.Told() && f.now.Sub(o.Opened) <= format.Week &&
			o.At(f.p.Root) {
			shared = shared && o.Trigger == trigger
		}
	}
	if times < 2 {
		return nil
	}
	text := "This is the " + ordinalWord(times) + " time this week"
	if times >= repeatOffender {
		// A repeat offender: the object is named, so the line reads
		// alone in a digest or a forwarded alert.
		text += " on " + objectName(f.p.Root)
	}
	if words, ok := triggerWords[trigger]; ok && shared {
		// Every time people heard about followed the same kind of
		// cause: that is the shape of the problem.
		text += ", each time after " + words
	}
	text += "." + lastTimeWords(f.p)
	return []sentence{{part: partRecurrence, text: text}}
}

// lastTimeWords say how the most recent occurrence of p's root people
// heard about ended, so a reader knows what worked before: " Last time
// it recovered after a rollback." Empty when that is unknown.
func lastTimeWords(p incident.Incident) string {
	for i := len(p.History) - 1; i >= 0; i-- {
		if o := p.History[i]; !o.Heard || !o.At(p.Root) {
			continue
		}
		how, ok := lastTimeHow[p.History[i].Fix]
		if !ok {
			return ""
		}
		return " Last time it recovered " + how + "."
	}
	return ""
}

// lastTimeHow words each fix for "Last time it recovered ...".
var lastTimeHow = map[incident.Fix]string{
	incident.FixRollback:     "after a rollback",
	incident.FixConfig:       "after a configuration fix",
	incident.FixNodeReplaced: "after its node was replaced",
	incident.FixChange:       "after a change",
	incident.FixNone:         "on its own",
}

// triggerWords say what a recurring incident keeps following.
var triggerWords = map[string]string{
	incident.TriggerRollout: "a rollout",
	incident.TriggerConfig:  "a configuration change",
	incident.TriggerNode:    "a node failure",
}

// pluralWord writes the plural of a kind word: "pods", "ingresses",
// "network policies".
func pluralWord(word string) string {
	switch {
	case strings.HasSuffix(word, "s"):
		return word + "es"
	case strings.HasSuffix(word, "y") && !strings.HasSuffix(word, "ay"):
		return word[:len(word)-1] + "ies"
	}
	return word + "s"
}
