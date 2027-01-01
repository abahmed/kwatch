package detectors

import (
	"regexp"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// maxNodeSignals bounds the node event findings of one node.
const maxNodeSignals = 3

// systemOOMReason is the kubelet's event for the kernel killing a
// process because the whole node ran out of memory, as opposed to a
// container hitting its own limit.
const systemOOMReason = "SystemOOM"

// oomVictimWords matches the victim in the kubelet's SystemOOM message.
var oomVictimWords = regexp.MustCompile(`victim process: ([^,\s]+)`)

// nodeProblemReasons are the event reasons node-problem-detector's
// shipped monitors write about a node, and the problem each one names.
var nodeProblemReasons = map[string]string{
	"KernelOops":                "a kernel oops",
	"TaskHung":                  "a hung kernel task",
	"DockerHung":                "a hung container runtime",
	"UnregisterNetDevice":       "a network device that cannot unregister",
	"FilesystemIsReadOnly":      "a read-only file system",
	"ReadonlyFilesystem":        "a read-only file system",
	"IOError":                   "a disk I/O error",
	"Ext4Error":                 "an ext4 file system error",
	"CorruptDockerImage":        "a corrupt container image layer",
	"CorruptDockerOverlay2":     "corrupt container storage",
	"FrequentKubeletRestart":    "a kubelet that keeps restarting",
	"FrequentDockerRestart":     "a container runtime that keeps restarting",
	"FrequentContainerdRestart": "a container runtime that keeps restarting",
}

// clockReasons are node problem events about the node's clock. They
// are worth quoting beside a failure, not a line of their own.
func clockReason(reason string) bool {
	return strings.HasPrefix(reason, "NTP") ||
		strings.HasPrefix(reason, "TimeSync")
}

// nodeProblemSource reports a monitor of node-problem-detector as the
// source of an event: its monitors are named "<x>-monitor" and
// "health-checker" after the config that runs them.
func nodeProblemSource(source string) bool {
	return strings.HasSuffix(source, "-monitor") ||
		source == "health-checker" || source == "node-problem-detector"
}

// nodeSignalFindings reports what the node says in events rather than
// conditions: a problem its node problem detector logs (kernel oops,
// hung tasks, a read-only file system) and a system OOM that no
// container's own OOM kill already accounts for and that a node under
// memory pressure already reports as such. A node that also has a
// True problem condition says it there; this adds nothing to it.
func nodeSignalFindings(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	if ctx.Model == nil || hasProblemCondition(e) {
		return nil
	}
	var out []detection.Finding
	byReason := map[string]bool{}
	for _, note := range ctx.Model.Notes(e.ID, ctx.Now.Add(-EventWindow)) {
		if !note.Warning || byReason[note.Reason] ||
			!nodeSignalNote(note) || staleNodeNote(e, note) {
			continue
		}
		if note.Reason == systemOOMReason &&
			(nodeShortOnMemory(e) || containerKillNear(ctx, e, note)) {
			continue
		}
		ctx.RecheckAfter(note.At.Add(EventWindow).Sub(ctx.Now) +
			1)
		byReason[note.Reason] = true
		out = append(out, keptSince(ctx, nodeSignalFinding(note)))
		if len(out) == maxNodeSignals {
			break
		}
	}
	return out
}

// hasProblemCondition reports a True condition of a type that no other
// check reads, which the condition findings already carry.
func hasProblemCondition(e inventory.Entity) bool {
	for _, conditionType := range extraConditionTypes(e) {
		if status, _, _ := condition(e, conditionType); status == "True" {
			return true
		}
	}
	return false
}

// maxSignalMessageRunes bounds the message kept as evidence.
const maxSignalMessageRunes = 300

// nodeSignalNote reports an event that is a node problem or a system
// OOM.
func nodeSignalNote(note inventory.Note) bool {
	if note.Reason == systemOOMReason {
		return true
	}
	_, named := nodeProblemReasons[note.Reason]
	return named || clockReason(note.Reason) && nodeProblemSource(note.Source)
}

// nodeSignalFinding words one such event.
func nodeSignalFinding(note inventory.Note) detection.Finding {
	f := detection.Finding{
		Reason:   reasons.NodeConditionPrefix + note.Reason,
		Severity: detection.Warning,
		Mode:     detection.NodeConditionModeOf(note.Reason),
		Since:    note.At,
		Evidence: []detection.Evidence{
			{Label: "event", Value: note.Reason}},
	}
	if message := strings.TrimSpace(note.Message); message != "" {
		if r := []rune(message); len(r) > maxSignalMessageRunes {
			message = string(r[:maxSignalMessageRunes]) + "…"
		}
		f.Evidence = append(f.Evidence,
			detection.Evidence{Label: "message", Value: message})
	}
	switch {
	case note.Reason == systemOOMReason:
		f.Summary = "Reports a system OOM: the kernel killed " +
			victimWords(note.Message) + " after the node ran out " +
			"of memory"
	case clockReason(note.Reason):
		f.Summary = "Reports a node clock that is out of sync (" +
			note.Reason + ", node problem detector)"
		f.Advisory = true
	default:
		f.Summary = "Reports " + note.Reason + ", " +
			nodeProblemReasons[note.Reason] + " (node problem detector)"
	}
	return f
}

// victimWords names the process the kernel killed, when the event does.
func victimWords(message string) string {
	if m := oomVictimWords.FindStringSubmatch(message); m != nil {
		return m[1]
	}
	return "a process"
}

// containerKillNear reports a container of the node that an OOM kill
// ended within nodeOOMSlack of the note: the container's own finding
// already says whether the node or its limit killed it.
func containerKillNear(
	ctx detection.Context, node inventory.Entity, note inventory.Note,
) bool {
	for _, pod := range ctx.Model.Related(node.ID, inventory.RunsOn,
		inventory.Incoming) {
		for _, c := range runningContainers(ctx, pod) {
			if !killedForMemory(c) {
				continue
			}
			gap := killTime(c).Sub(note.At)
			if gap <= nodeOOMSlack && gap >= -nodeOOMSlack {
				return true
			}
		}
	}
	return false
}

// killedForMemory reports a container whose last run ended OOMKilled.
func killedForMemory(c inventory.Entity) bool {
	return text(c, kube.AttrLastReason) == reasons.OOMKilled ||
		text(c, kube.AttrStateReason) == reasons.OOMKilled
}
