package dashboard

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
	"github.com/abahmed/kwatch/internal/redact"
)

// target is the issue a question about "it" means: the most urgent open
// one, or, for a question about the past, the newest recorded one.
func (q asked) target() (incident.Incident, []incident.Incident, bool) {
	list := q.open()
	if q.period.Kind != question.PeriodNow {
		// With nothing recorded in that time, what is open now is meant:
		// "weekend on call, where do I start".
		if past := q.recorded(); len(past) > 0 {
			list = past
		}
	}
	if len(list) == 0 {
		return incident.Incident{}, nil, false
	}
	return list[0], list[:1], true
}

// nothingOpen answers a question about a problem that is not there.
func (q asked) nothingOpen() string {
	return "No problem is open for " + q.subject.label() + "."
}

// others says the answer covers one of several open issues.
func (q asked) others() string {
	if q.period.Kind != question.PeriodNow && len(q.recorded()) == 0 &&
		len(q.open()) > 0 {
		return " (This is open now; kwatch recorded nothing for the time " +
			"you asked about.)"
	}
	if n := len(q.open()); n > 1 && q.period.Kind == question.PeriodNow {
		return fmt.Sprintf(" (The most urgent of %d open problems.)", n)
	}
	return ""
}

func (q asked) impact() (string, []incident.Incident) {
	p, about, ok := q.target()
	if !ok {
		text := q.nothingOpen() + " Nothing is affected."
		if q.subject.name != "" {
			text += " " + q.usersText()
		}
		return text, nil
	}
	d := q.s.detailOf(q.v, p)
	var names []string
	for _, a := range d.Affected {
		if a.Status != statusCause && a.Status != statusGone {
			names = append(names, a.Kind+" "+a.Name)
		}
	}
	text := "Affected: " + strings.Join(names[:min(len(names), 4)], ", ")
	if more := len(names) - 4; more > 0 {
		text += " and " + plural(more, "more")
	}
	if len(names) == 0 {
		text = "kwatch lists no affected object for this issue"
	}
	text = sentence(text)
	if d.Summary != nil && d.Summary.Users != nil {
		text += " " + sentence(d.Summary.Users.Text)
	}
	return text + q.others(), about
}

// fix is the issue's first step, its command apart.
func (q asked) fix(out *AskResponse) []incident.Incident {
	p, about, ok := q.target()
	if !ok {
		out.Answer = q.nothingOpen()
		// A wish to restart or roll back stands without a problem.
		try := *out
		if q.byHand(&try); strings.HasPrefix(try.Command,
			"kubectl rollout ") {
			out.Answer, out.Command = try.Answer, try.Command
		}
		return nil
	}
	steps := q.s.detailOf(q.v, p).FixSteps
	if len(steps) == 0 || onlyLooks(steps[0].Command) {
		if text, command := q.repair(p); text != "" {
			out.Answer, out.Command = text+q.others(), command
			return about
		}
	}
	if len(steps) == 0 {
		out.Answer = "kwatch has no fix step for this issue." +
			q.others()
		return about
	}
	text := strings.TrimRight(strings.TrimSpace(steps[0].Text), ".:")
	if text == "" {
		text = "Run this"
	}
	command := steps[0].Command
	if p.Root.Kind == kube.KindHelmRelease && onlyLooks(command) {
		// Helm recorded the error; the history does not show it.
		text = "Read the error Helm recorded"
		command = "helm status " + p.Root.Name + " -n " + p.Root.Namespace
	}
	if p.Cause == nil && onlyLooks(steps[0].Command) {
		text = "kwatch does not know the cause yet, so start by looking. " +
			text
	}
	out.Answer = sentence(text) + q.others()
	out.Command = command
	return about
}

// fixNamed is the fix, saying what it repairs when the question did not.
func (q asked) fixNamed(out *AskResponse) []incident.Incident {
	about := q.fix(out)
	if len(about) == 0 || q.subject.name != "" {
		return about
	}
	root := about[0].Root
	if root.Name == "" || strings.Contains(out.Answer, root.Name) {
		return about
	}
	name := root.Name
	if root.Namespace != "" {
		name = root.Namespace + "/" + name
	}
	kind := kindWord(root.Kind)
	if root.Kind == kube.KindHelmRelease {
		kind = "Helm release"
	}
	out.Answer = "For " + kind + " " + name + ": " + out.Answer
	return about
}

// keptLogs are the log lines kwatch captured with an issue.
func (q asked) keptLogs() (string, []incident.Incident) {
	list := q.open()
	if q.period.Kind != question.PeriodNow || len(list) == 0 {
		list = q.recorded()
	}
	for i, p := range list {
		if line := q.capturedLine(p); line != "" {
			return line, list[i : i+1]
		}
	}
	return "kwatch holds no log lines for " + q.subject.label() +
		". It keeps them only with an issue.", list[:min(len(list), 1)]
}

// capturedLine is the line the issue holds, wherever it is kept: the
// captured log, the cause's error or a member's own words.
func (q asked) capturedLine(p incident.Incident) string {
	if d := q.s.detailOf(q.v, p); d.Summary != nil {
		for _, proof := range d.Summary.Proof {
			if proof.Kind == "log" && proof.Detail != "" {
				return "Captured log line: " + proof.Detail
			}
		}
	}
	said := ""
	if p.Cause != nil {
		said = p.Cause.SharedError
	}
	if said == "" {
		said = memberSaid(p)
	}
	if said == "" {
		return ""
	}
	said, _, _ = strings.Cut(redact.Evidence(said), "\n")
	said, _ = shortText(said, maxProofDetail)
	return "Captured error: " + said
}

func memberSaid(p incident.Incident) string {
	findings := slices.SortedFunc(maps.Values(p.Members),
		func(a, b detection.Finding) int {
			return compareEntities(a.Entity, b.Entity)
		})
	for _, label := range []string{detection.EvidenceLogLine,
		detection.EvidenceError, detection.EvidenceProbeLog, "message"} {
		for _, f := range findings {
			for _, e := range f.Evidence {
				if e.Label == label && e.Value != "" {
					return e.Value
				}
			}
		}
	}
	return ""
}

// state is the settings the question names, else the replicas and image.
func (q asked) state() string {
	m := q.s.sources.model.Load()
	if m != nil && q.subject.name == "" {
		return q.running(*m)
	}
	if m == nil {
		return "kwatch holds the state of one workload at a time: name it."
	}
	if text := q.allSettings(); text != "" {
		return text
	}
	var parts []string
	for _, id := range q.subject.ids {
		if text := workloadState(*m, id); text != "" {
			parts = append(parts, text)
		}
	}
	if len(parts) == 0 {
		return "kwatch does not hold that about " + q.subject.label() + "."
	}
	return strings.Join(parts[:min(len(parts), 2)], " ")
}

// wantedReplicas is how many pods a workload should run: a DaemonSet
// has no replica count of its own, one per node that takes it.
func wantedReplicas(e inventory.Entity) float64 {
	if e.ID.Kind == kube.KindDaemonSet {
		return number(e, kube.AttrDesiredReplicas)
	}
	return number(e, kube.AttrReplicas)
}

func workloadState(m inventory.Reader, id inventory.EntityID) string {
	e, ok := m.Entity(id)
	if !ok {
		return ""
	}
	var facts []string
	if _, ok := e.Attribute(kube.AttrReadyReplicas); ok {
		facts = append(facts, fmt.Sprintf("%.0f of %.0f replicas ready",
			number(e, kube.AttrReadyReplicas), wantedReplicas(e)))
		if _, ok := e.Attribute(kube.AttrUpdatedReplicas); ok &&
			number(e, kube.AttrUpdatedReplicas) <
				wantedReplicas(e) {
			facts = append(facts, fmt.Sprintf("%.0f updated",
				number(e, kube.AttrUpdatedReplicas)))
		}
	}
	var images []string
	for _, pod := range incident.PodsOf(m, id, nil) {
		for _, c := range containerIDs(m, pod) {
			container, _ := m.Entity(c)
			image := text(container, kube.AttrImage)
			if image != "" && !slices.Contains(images, image) {
				images = append(images, shortImage(image))
			}
		}
	}
	slices.Sort(images)
	images = slices.Compact(images)
	if len(images) > 0 {
		facts = append(facts, "image "+strings.Join(images, ", "))
	}
	if keys := text(e, kube.AttrKeys); id.Kind == kube.KindConfigMap &&
		keys != "" {
		facts = append(facts, "holds the keys "+
			listed(strings.Split(keys, ",")))
	}
	if len(facts) == 0 {
		return ""
	}
	return sentence(string(id.Kind) + " " + id.Namespace + "/" + id.Name +
		": " + strings.Join(facts, ", "))
}
