package dashboard

import (
	"fmt"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// maxEnvTold bounds the variable names one answer lists.
const maxEnvTold = 5

type settingWord struct {
	words *question.Pattern
	read  func(asked, inventory.Reader, inventory.EntityID) string
}

// settingWords are the settings a question can ask for by name.
var settingWords = []settingWord{
	{question.Words(`\bports?\b`), asked.portsOf},
	{question.Words(`\bprobes?\b|\bhealth ?checks?\b`),
		func(_ asked, m inventory.Reader, id inventory.EntityID) string {
			return ofContainers(m, id, "probes ", kube.AttrProbes)
		}},
	{question.Words(`\b(?:auto ?scal\w*|hpa|(?:max|min)\w* ` +
		`(?:replicas?|pods?))\b`), asked.scalerOf},
	{question.Words(`\b(?:schedule|cron)\b`),
		func(_ asked, m inventory.Reader, id inventory.EntityID) string {
			return attributeOf(m, id, "schedule ", kube.AttrSchedule)
		}},
	{question.Words(`\bnodes?\b|\brunning on\b`), asked.nodesOf},
	{question.Words(`\b(?:env|environment|variables?|flags?)\b`),
		asked.envOf},
}

// settings are the settings of id the question names.
func (q asked) settings(m inventory.Reader, id inventory.EntityID) string {
	var facts []string
	for _, s := range settingWords {
		if s.words.MatchString(q.text) {
			if fact := s.read(q, m, id); fact != "" {
				facts = append(facts, fact)
			}
		}
	}
	if len(facts) == 0 {
		return ""
	}
	return sentence(string(id.Kind) + " " + id.Namespace + "/" + id.Name +
		": " + strings.Join(facts, ", "))
}

// allSettings are those of every object of the name.
func (q asked) allSettings() string {
	model := q.s.sources.model.Load()
	if model == nil {
		return ""
	}
	var parts []string
	for _, id := range q.subject.ids {
		if fact := q.settings(*model, id); fact != "" {
			parts = append(parts, fact)
		}
	}
	return strings.Join(parts[:min(len(parts), 2)], " ")
}

func attributeOf(
	m inventory.Reader, id inventory.EntityID, label, name string,
) string {
	e, _ := m.Entity(id)
	value := text(e, name)
	if value == "" {
		return ""
	}
	return label + strings.ReplaceAll(value, ",", ", ")
}

func ofContainers(
	m inventory.Reader, id inventory.EntityID, label, name string,
) string {
	var found []string
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, c := range containerIDs(m, pod) {
			_, container, _ := strings.Cut(c.Name, "/")
			value := attributeOf(m, c, "", name)
			if value == "" {
				continue
			}
			value += " (container " + container + ")"
			if !slices.Contains(found, value) {
				found = append(found, value)
			}
		}
	}
	if len(found) == 0 {
		return ""
	}
	return label + strings.Join(found, ", ")
}

func (q asked) portsOf(m inventory.Reader, id inventory.EntityID) string {
	if id.Kind == kube.KindService {
		return attributeOf(m, id, "ports ", kube.AttrPorts)
	}
	return ofContainers(m, id, "ports ", kube.AttrContainerPorts)
}

func (q asked) scalerOf(m inventory.Reader, id inventory.EntityID) string {
	for _, hpa := range m.Related(id, inventory.Scales,
		inventory.Incoming) {
		e, ok := m.Entity(hpa)
		if _, has := e.Attribute(kube.AttrMaxReplicas); ok && has {
			return fmt.Sprintf("autoscaler %s keeps %.0f to %.0f replicas",
				hpa.Name, max(number(e, kube.AttrMinReplicas), 1),
				number(e, kube.AttrMaxReplicas)) + scalerNow(e)
		}
	}
	if incident.IsWorkload(id.Kind) {
		return "no autoscaler"
	}
	return ""
}

// scalerNow is how many replicas an autoscaler runs and what stops it.
func scalerNow(e inventory.Entity) string {
	now := ""
	if _, ok := e.Attribute(kube.AttrCurrentReplicas); ok {
		now = fmt.Sprintf(", %.0f now", number(e, kube.AttrCurrentReplicas))
		if number(e, kube.AttrCurrentReplicas) >=
			number(e, kube.AttrMaxReplicas) {
			now += " (its maximum)"
		}
	}
	for _, name := range []string{"AbleToScale", "ScalingActive"} {
		key := kube.ConditionKey(name)
		if text(e, key) != "False" {
			continue
		}
		if why := text(e, key+kube.AttrConditionMessage); why != "" {
			return now + "; it can't scale: " + why
		}
		return now + "; it can't scale"
	}
	return now
}

func (q asked) nodesOf(m inventory.Reader, id inventory.EntityID) string {
	var nodes []string
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, node := range m.Related(pod, inventory.RunsOn,
			inventory.Outgoing) {
			if !slices.Contains(nodes, node.Name) {
				nodes = append(nodes, node.Name)
			}
		}
	}
	if len(nodes) == 0 {
		return ""
	}
	slices.Sort(nodes)
	return "runs on " + strings.Join(nodes[:min(len(nodes), 4)], ", ")
}

// envOf lists the names of the variables; kwatch never keeps a value.
func (q asked) envOf(m inventory.Reader, id inventory.EntityID) string {
	e, _ := m.Entity(id)
	names := slices.DeleteFunc(strings.Fields(text(e, kube.AttrTemplateEnv)),
		func(n string) bool { return n == kube.EnvFromMark })
	if len(names) == 0 {
		return ""
	}
	list := strings.Join(names[:min(len(names), maxEnvTold)], ", ")
	if more := len(names) - maxEnvTold; more > 0 {
		list += " and " + plural(more, "more")
	}
	return "sets " + list + " (kwatch does not read the values)"
}
