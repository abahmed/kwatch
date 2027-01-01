package dashboard

import (
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
	"github.com/abahmed/kwatch/internal/redact"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// This file answers "why" and "how do I fix it" from the account of the
// issue's own message. The message is written once, from facts kwatch
// checked, so the answer stays the same while a container restarts.

const (
	// maxToldWhy bounds the sentences of a cause.
	maxToldWhy = 3
	// noSuchImage is how the message says that a tag is not there.
	noSuchImage = "image or tag does not exist"
	fixPrefix   = "Fix: "
)

// toldWhy is the cause and its proof as the issue's message says them,
// without what title already says; "" when the message named none.
func (q asked) toldWhy(p incident.Incident, title string) string {
	var out []string
	if causeMissing(p) && !strings.Contains(title, "does not exist") {
		out = append(out, "The "+objectWords(p.Cause.Root)+
			" does not exist.")
	}
	if c, ok := q.imageNotFound(p); ok && len(whyLines(p)) == 0 {
		out = append(out, "The registry has no image "+c.Image+".")
	}
	for _, line := range whyLines(p) {
		if line = q.localTimes(line); !strings.Contains(title, line) {
			out = append(out, line)
		}
	}
	return strings.Join(out[:min(len(out), maxToldWhy)], " ")
}

// whyLines are the finished sentences of the cause. A long quote is a
// line of its own there ("… (error:", the quote, ")."): it is left out
// with its brackets.
func whyLines(p incident.Incident) []string {
	var out []string
	for _, l := range p.Said.Lines {
		text := strings.TrimSpace(redact.Credentials(l.Text))
		switch {
		case !l.Why || strings.HasPrefix(text, "Proof: "):
			continue
		case l.Code:
			// "The scheduler says" has nothing left to say without its
			// quote.
			if n := len(out) - 1; n >= 0 && !strings.HasSuffix(out[n], ".") &&
				!strings.Contains(out[n], " (") {
				out = out[:n]
			}
			continue
		case text == ")." && len(out) > 0:
			last := out[len(out)-1]
			if at := strings.LastIndex(last, " ("); at > 0 {
				out[len(out)-1] = last[:at] + "."
			}
			continue
		}
		out = append(out, strings.TrimSuffix(text, " Confirmed."))
	}
	return out
}

// repair is what to change, when the issue's first step only looks.
func (q asked) repair(p incident.Incident) (text, command string) {
	if text, command = q.missingEnv(p); text != "" {
		return text, command
	}
	if fix := toldFix(p); fix != "" {
		return upperFirst(q.localTimes(redact.Credentials(fix))), ""
	}
	if text, command = q.missingImage(p); text != "" {
		return text, command
	}
	return q.missingObject(p)
}

// toldFix is the setting to change as the message says it, or "".
func toldFix(p incident.Incident) string {
	for _, l := range p.Said.Lines {
		if fix, ok := strings.CutPrefix(l.Text, fixPrefix); ok && l.Action {
			return fix
		}
	}
	return ""
}

// missingImage is the repair of a tag its registry does not have.
func (q asked) missingImage(p incident.Incident) (text, command string) {
	c, ok := q.imageNotFound(p)
	if !ok {
		return "", ""
	}
	owner := strings.ToLower(string(p.Root.Kind)) + "/" + p.Root.Name
	return "Correct the image of container " + c.Container + " in " +
			owner + ": " + c.Image + " does not exist.",
		"kubectl -n " + p.Root.Namespace + " edit " + owner
}

// imageNotFound is the container that waits for an image its registry
// does not have, by the kubelet's own answer.
func (q asked) imageNotFound(p incident.Incident) (ContainerRow, bool) {
	m := q.s.sources.model.Load()
	if m == nil {
		return ContainerRow{}, false
	}
	known := p.Cause != nil && p.Cause.Mode == explain.ModeOwnMissingImage ||
		strings.Contains(strings.Join(whyLines(p), " "), noSuchImage)
	rows, _ := containersOf(*m, p)
	for _, c := range rows {
		if !strings.Contains(c.StateReason, "Image") || c.Image == "" {
			continue
		}
		answer, _ := (*m).Attribute(kube.ContainerID(c.Namespace, c.Pod,
			c.Container), kube.AttrMessage)
		mode, _ := explain.OwnLogMode(answer.Value.AsText())
		if known || mode == explain.ModeOwnMissingImage {
			return c, true
		}
	}
	return ContainerRow{}, false
}

// missingConfig is the kubelet's answer for a reference to a configmap or
// secret that is not there.
var missingConfig = question.Words(
	`\b(configmap|secret) "([^"]+)" not found`)

// missingObject is the repair when the cause is an object that is not
// there.
func (q asked) missingObject(p incident.Incident) (text, command string) {
	if m := missingConfig.FindStringSubmatch(strings.Join(whyLines(p),
		" ")); m != nil {
		return "Create the " + m[1] + " " + m[2] + " in " +
			p.Root.Namespace + ", or correct the name where it is used.", ""
	}
	if !causeMissing(p) && (p.Cause == nil || p.Cause.Root.Name == "" ||
		!strings.Contains(titleFor(p, q.s.texts.redact),
			" "+p.Cause.Root.Name+" does not exist")) {
		return "", ""
	}
	return "Create the " + objectWords(p.Cause.Root) +
		", or correct the name where it is used.", ""
}

// causeMissing reports a cause that is an object the cluster lacks.
func causeMissing(p incident.Incident) bool {
	return p.Cause != nil && p.Cause.Root.Name != "" &&
		p.Cause.Mode == explain.ModeMissing
}

// objectWords is "configmap api-config in shop".
func objectWords(id inventory.EntityID) string {
	text := strings.ToLower(string(id.Kind)) + " " + id.Name
	if id.Namespace != "" {
		text += " in " + id.Namespace
	}
	return text
}

var utcClock = question.Words(`\b\d\d:\d\d UTC\b`)

// localTimes writes the message's UTC clock times in the reader's zone,
// like every other time of the answer.
func (q asked) localTimes(text string) string {
	return utcClock.ReplaceAllStringFunc(text, func(found string) string {
		t, err := time.Parse("15:04 UTC", found)
		if err != nil {
			return found
		}
		day := q.now.UTC()
		return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(),
			t.Minute(), 0, 0, time.UTC).In(q.zone).Format("15:04")
	})
}
