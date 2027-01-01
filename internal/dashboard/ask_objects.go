package dashboard

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Settings held by the objects around a workload: its certificate, its
// policies, its volumes, its account.
var (
	certWords = regexp.MustCompile(`\b(?:certs?|certificates?|tls|ssl)\b`)
	// plainSettings name a setting so plainly that the model need not say
	// whether the question is about the state.
	plainSettings = regexp.MustCompile(`\b(?:certs?|certificates?|` +
		`network ?polic(?:y|ies)|service ?accounts?|` +
		`(?:run(?:s|ning)?|as) (?:as )?root|privileged|pdb|disruption ` +
		`budget|update strategy|rolling update|(?:memory|cpu|resource) ` +
		`(?:limits?|requests?)|(?:limits?|requests?) (?:and|&) ` +
		`(?:limits?|requests?)|suspended|next run|last run|` +
		`(?:cluster ?)?ip address|cluster ?ip|pvcs?|hpa|auto ?scal\w*|` +
		`ingress (?:class|host|url))\b`)
	// guardWords name what can hold a healthy workload back: its scaler
	// and its network policies.
	guardWords = regexp.MustCompile(`\bhpa\b|\bauto ?scal\w*\b|` +
		`\bnetwork ?polic(?:y|ies)\b|\brunning since\b|\buptime\b|` +
		`\b(?:since when|how long) .*\b(?:up|running)\b`)
	whyWords = regexp.MustCompile(`\bwhy\b|\bhow (?:do|can|to)\b`)
)

func init() {
	settingWords = append(settingWords, []settingWord{
		{certWords, asked.certsOf},
		{regexp.MustCompile(`\b(?:limits?|requests?)\b`), asked.limitsOf},
		{regexp.MustCompile(`\bnetwork ?polic(?:y|ies)\b`),
			selectedBy(kube.KindNetworkPolicy, "network policy",
				"no network policy selects its pods")},
		{regexp.MustCompile(`\b(?:pdb|disruption budgets?)\b`),
			selectedBy(kube.KindPDB, "disruption budget",
				"no disruption budget covers its pods")},
		{regexp.MustCompile(`\bservice ?accounts?\b`), asked.accountOf},
		{regexp.MustCompile(`\b(?:root|privileged|run as|runs as)\b`),
			asked.userOf},
		{regexp.MustCompile(`\b(?:volumes?|pvcs?|storage)\b`),
			asked.volumesOf},
		{regexp.MustCompile(`\b(?:update )?strategy\b|\brolling update\b`),
			func(_ asked, m inventory.Reader,
				id inventory.EntityID) string {
				return attributeOf(m, id, "update strategy ",
					kube.AttrUpdateStrategy)
			}},
		{regexp.MustCompile(`\b(?:schedule\w*|cron|suspended|next run|` +
			`last run)\b`), asked.runsOf},
		{regexp.MustCompile(`\b(?:ip|address)\b`),
			func(_ asked, m inventory.Reader,
				id inventory.EntityID) string {
				return attributeOf(m, id, "cluster IP ",
					kube.AttrClusterIP)
			}},
		{regexp.MustCompile(`\b(?:uptime|(?:last|since) restart\w*|` +
			`running since|(?:since when|how long) .*(?:up|` +
			`running))\b`), asked.runningFor},
	}...)
}

// certsOf is the end of every certificate the pods or the routes to
// them name.
func (q asked) certsOf(m inventory.Reader, id inventory.EntityID) string {
	if !incident.IsWorkload(id.Kind) {
		return ""
	}
	targets, _ := q.fronts(m)
	from := slices.Clone(targets)
	for _, target := range targets {
		from = append(from, m.Related(target, inventory.RoutesTo,
			inventory.Incoming)...)
	}
	var found []string
	for _, by := range from {
		for _, to := range m.Related(by, inventory.References,
			inventory.Outgoing) {
			e, _ := m.Entity(to)
			ends := timeOf(e, kube.AttrCertExpiry)
			if ends.IsZero() {
				continue
			}
			verb := "ends"
			if ends.Before(q.now) {
				verb = "ended"
			}
			text := "certificate " + to.Name + " " + verb + " on " +
				ends.In(q.zone).Format("2 Jan 2006")
			if !slices.Contains(found, text) {
				found = append(found, text)
			}
		}
	}
	if len(found) == 0 {
		return "kwatch sees no certificate it uses"
	}
	slices.Sort(found)
	return strings.Join(found[:min(len(found), 3)], ", ")
}

// limitsOf is what the containers ask for and may use.
func (q asked) limitsOf(m inventory.Reader, id inventory.EntityID) string {
	var found []string
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, c := range containerIDs(m, pod) {
			e, _ := m.Entity(c)
			_, name, _ := strings.Cut(c.Name, "/")
			text := "container " + name +
				": memory request " + memorySet(e, kube.AttrMemoryReq) +
				", limit " + memorySet(e, kube.AttrMemoryLimit) +
				"; CPU request " + cpuSet(e, kube.AttrCPUReq) +
				", limit " + cpuSet(e, kube.AttrCPULimit)
			if !slices.Contains(found, text) {
				found = append(found, text)
			}
		}
	}
	return strings.Join(found[:min(len(found), 3)], "; ")
}

func memorySet(e inventory.Entity, name string) string {
	if n := number(e, name); n > 0 {
		return memoryAmount(int64(n))
	}
	return "not set"
}

func cpuSet(e inventory.Entity, name string) string {
	if n := number(e, name); n > 0 {
		return detection.CPUText(n)
	}
	return "not set"
}

// selectedBy names the policies of one kind that select the pods.
func selectedBy(kind inventory.Kind, label, none string) func(
	asked, inventory.Reader, inventory.EntityID) string {
	return func(_ asked, m inventory.Reader,
		id inventory.EntityID) string {
		if !incident.IsWorkload(id.Kind) {
			return ""
		}
		var names []string
		for _, pod := range incident.PodsOf(m, id, nil) {
			for _, by := range selecting(m, pod, kind) {
				if name := by.Name + policyReach(m, by); !slices.Contains(
					names, name) {
					names = append(names, name)
				}
			}
		}
		if len(names) == 0 {
			return none
		}
		slices.Sort(names)
		return label + " " + strings.Join(names[:min(len(names), 3)], ", ")
	}
}

// policyReach is what a network policy does to the traffic of the pods it
// selects; empty when its rules are not known.
func policyReach(m inventory.Reader, id inventory.EntityID) string {
	if id.Kind != kube.KindNetworkPolicy {
		return ""
	}
	e, _ := m.Entity(id)
	rules, ok := kube.ParsePolicyRules(text(e, kube.AttrPolicyRules))
	if !ok {
		return ""
	}
	var does []string
	for _, way := range []struct {
		applies bool
		rules   []kube.PolicyRule
		name    string
	}{
		{rules.Ingress, rules.In, "incoming"},
		{rules.Egress, rules.Out, "outgoing"},
	} {
		switch {
		case !way.applies, slices.ContainsFunc(way.rules, openRule):
		case len(way.rules) == 0:
			does = append(does, "allows no "+way.name+" traffic")
		default:
			does = append(does, "allows only the "+way.name+
				" traffic its rules name")
		}
	}
	if len(does) == 0 {
		return ""
	}
	return " (" + strings.Join(does, ", ") + ")"
}

// openRule reports a rule that lets every peer in on every port.
func openRule(r kube.PolicyRule) bool {
	return len(r.Peers) == 0 && len(r.Ports) == 0
}

func (q asked) accountOf(
	m inventory.Reader, id inventory.EntityID,
) string {
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, to := range m.Related(pod, inventory.References,
			inventory.Outgoing) {
			if to.Kind == kube.KindAccount {
				return "service account " + to.Name
			}
		}
	}
	return ""
}

func (q asked) userOf(m inventory.Reader, id inventory.EntityID) string {
	text := ofContainers(m, id, "runs as ", kube.AttrRunsAs)
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, c := range containerIDs(m, pod) {
			e, _ := m.Entity(c)
			if _, ok := e.Attribute(kube.AttrPrivileged); ok {
				return strings.TrimPrefix(text+", privileged", ", ")
			}
		}
	}
	if text == "" && incident.IsWorkload(id.Kind) {
		return "kwatch holds no user its containers run as"
	}
	return text
}

// volumesOf are the claims the pods mount and how full they are.
func (q asked) volumesOf(
	m inventory.Reader, id inventory.EntityID,
) string {
	if !incident.IsWorkload(id.Kind) {
		return ""
	}
	var found []string
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, claim := range m.Related(pod, inventory.Mounts,
			inventory.Outgoing) {
			text := "volume claim " + claim.Name
			e, _ := m.Entity(claim)
			if _, ok := e.Attribute(kube.AttrVolumeUsedPct); ok {
				text += fmt.Sprintf(" (%.0f%% full)",
					number(e, kube.AttrVolumeUsedPct))
			}
			if !slices.Contains(found, text) {
				found = append(found, text)
			}
		}
	}
	if len(found) == 0 {
		return "no volume claim"
	}
	slices.Sort(found)
	return strings.Join(found[:min(len(found), 3)], ", ")
}

// runsOf is when a CronJob runs, ran and whether it is on hold.
func (q asked) runsOf(m inventory.Reader, id inventory.EntityID) string {
	if id.Kind != kube.KindCronJob {
		return ""
	}
	e, _ := m.Entity(id)
	facts := []string{"not suspended"}
	if a, ok := e.Attribute(kube.AttrSuspended); ok {
		if on, _ := a.Value.AsBool(); on {
			facts[0] = "suspended"
		}
	}
	for _, at := range []struct{ label, name string }{
		{"next run ", kube.AttrNextRun},
		{"last started ", kube.AttrLastSchedule},
		{"last succeeded ", kube.AttrLastSuccess},
	} {
		if t := timeOf(e, at.name); !t.IsZero() {
			facts = append(facts, at.label+q.when(t))
		}
	}
	return strings.Join(facts, ", ")
}

// runningFor is since when the longest and the newest container run.
func (q asked) runningFor(
	m inventory.Reader, id inventory.EntityID,
) string {
	var oldest, newest time.Time
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, c := range containerIDs(m, pod) {
			e, _ := m.Entity(c)
			t := timeOf(e, kube.AttrStartedAt)
			if t.IsZero() {
				continue
			}
			if oldest.IsZero() || t.Before(oldest) {
				oldest = t
			}
			if t.After(newest) {
				newest = t
			}
		}
	}
	switch {
	case oldest.IsZero():
		return ""
	case oldest.Equal(newest):
		return "running since " + q.when(oldest)
	}
	return "running since " + q.when(oldest) +
		", newest container since " + q.when(newest)
}
