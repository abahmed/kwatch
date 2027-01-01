package dashboard

import (
	"fmt"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// errorWords asks for the error text itself; "error rate" is a number.
var errorWords = question.Words(`^(?:\w+, )?(?:please |can you |could ` +
	`you |just )*` +
	`(?:(?:show|list|give|get|print|display|see)\b.*|(?:the )?(?:last|` +
	`latest|recent)(?: few| \d+)? )\berrors?` +
	`(?: (?:messages?|text|lines?|logs?))?` +
	`(?: (?:of|for|from|in|on) [^?]*)?(?:,? please)?[?.! ]*$`)

// errorText asks for the words of the error, not for what is wrong.
var errorText = question.Words(`\b(?:logs?|messages?|text|lines?|` +
	`exact|full|raw|prints?|traces?)\b`)

// errors tells one fact: the captured error of the open issues, at most
// three. The log answers when its lines are asked for or nothing is open,
// the problem when kwatch captured no error of it.
func (q asked) errors(out *AskResponse) {
	open := q.open()
	named := q.subject.name != ""
	if len(open) == 0 || (named || len(open) == 1) &&
		errorText.MatchString(q.text) {
		out.Kind = "logs"
		q.reply(out.Kind, out)
		if named && len(open) == 0 && len(out.Lines) == 0 &&
			!errorText.MatchString(q.text) {
			// No error to show: that nothing is wrong is the answer.
			out.Kind, out.facts = "problems", nil
			q.reply(out.Kind, out)
		}
		return
	}
	text, about := q.captured(open)
	if named && len(about) == 0 {
		out.Kind = "problems"
		q.reply(out.Kind, out)
		return
	}
	out.Kind, out.Answer = "logs", text
	out.facts = []string{"problems"}
	if errorText.MatchString(q.text) {
		out.facts = []string{"logs"}
	}
	q.link(out, about)
}

// captured quotes the error kwatch kept with each open issue.
func (q asked) captured(open []incident.Incident) (
	string, []incident.Incident,
) {
	var parts []string
	var about []incident.Incident
	for _, p := range open {
		line := q.capturedLine(p)
		if line == "" {
			continue
		}
		about = append(about, p)
		if len(parts) < 3 {
			_, line, _ = strings.Cut(line, ": ")
			parts = append(parts, rootLabel(p)+": "+line)
		}
	}
	if len(parts) == 0 {
		return "kwatch captured no error text for the " +
			plural(len(open), "open problems") + ".", nil
	}
	text := strings.Join(parts, "; ")
	if more := len(about) - len(parts); more > 0 {
		text += "; and " + plural(more, "more")
	}
	if none := len(open) - len(about); none > 0 {
		text += fmt.Sprintf(". %d of %d open problems have no captured "+
			"error", none, len(open))
	}
	return text + ".", about
}

func rootLabel(p incident.Incident) string {
	if p.Root.Namespace == "" {
		return p.Root.Name
	}
	return p.Root.Namespace + "/" + p.Root.Name
}

// onlyLooks reports a step that reads the cluster and repairs nothing.
func onlyLooks(command string) bool {
	return command == "" || strings.Contains(command, " logs ") ||
		strings.Contains(command, " describe ") ||
		strings.Contains(command, "kubectl get ") ||
		strings.Contains(command, " rollout status ") ||
		strings.HasPrefix(command, "helm history ") ||
		strings.HasPrefix(command, "helm status ")
}

// missingEnv is the repair when the issue's error names a variable that
// its workload's pod template does not declare. It reads the kept error
// and the live template, not the finding: that comes and goes with
// every restart, and the answer must not.
func (q asked) missingEnv(p incident.Incident) (text, command string) {
	m := q.s.sources.model.Load()
	if m == nil || (p.Cause != nil && p.Cause.Change != nil) {
		return "", ""
	}
	name := kube.MissingEnvName(q.capturedLine(p))
	if name == "" {
		return "", ""
	}
	declared, known := kube.TemplateDeclaresEnv(*m, p.Root, name)
	if declared || !known {
		return "", ""
	}
	owner := strings.ToLower(string(p.Root.Kind)) + "/" + p.Root.Name
	return "Add " + name + " to the env of " + owner +
			"; it needs it to start and does not have it.",
		"kubectl -n " + p.Root.Namespace + " edit " + owner
}

const (
	// quickRestarts is how many restarts the first minutes can hold.
	quickRestarts = 10
	// slowRestart is the kubelet's longest wait between restarts.
	slowRestart = 5 * time.Minute
)

// olderCrash describes a container that restarted more often than it
// could have since the issue began for kwatch: each crash moves the
// known start forward, so that time is not when the trouble started.
func (q asked) olderCrash(p incident.Incident) string {
	m := q.s.sources.model.Load()
	if m == nil || !p.Resolved.IsZero() {
		return ""
	}
	rows, _ := containersOf(*m, p)
	if len(rows) == 0 {
		return ""
	}
	possible := quickRestarts + int(q.now.Sub(p.Opened)/slowRestart)
	if rows[0].Restarts <= possible {
		return ""
	}
	text := fmt.Sprintf("%d restarts since its pod was created",
		rows[0].Restarts)
	pod, ok := (*m).Entity(inventory.CoreID(kube.KindPod,
		rows[0].Namespace, rows[0].Pod))
	if !ok {
		return text
	}
	if at, ok := pod.Attribute(kube.AttrCreated); ok &&
		!at.Value.AsTime().IsZero() {
		text += " at " + q.when(at.Value.AsTime())
	}
	return text
}

// sinceWords is the start of p for a list.
func (q asked) sinceWords(p incident.Incident) string {
	if q.olderCrash(p) != "" || q.seenOnly(p.Opened) {
		return "first seen " + q.when(p.Opened)
	}
	return "since " + q.when(p.Opened)
}
