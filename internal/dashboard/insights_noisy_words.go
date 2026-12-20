package dashboard

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// item words the group: its kind, evidence, advice and the setting to
// change. wide is how many workloads were noisy on the group's reason.
func (g *noisyGroup) item(
	red func(string) string, wide int,
) InsightNoisy {
	it := InsightNoisy{ID: g.latest.ID, Messages: g.messages,
		Title: red(rootWords(g.latest.Root))}
	told := "Told " + strconv.Itoa(g.messages) +
		" times in the last 7 days"
	switch {
	case g.pages >= noisyMinPages && g.clean == g.pages && !g.lossy:
		it.Kind = NoisyPagedSelfCleared
		it.Evidence = "Paged " + strconv.Itoa(g.pages) + " times in " +
			"the last 7 days; every one cleared on its own within " +
			"10 minutes, with no change by a person and no lost " +
			"traffic." + g.ackNote()
	case g.pages == 0 && g.blips >= noisyMinBlips && !g.lossy:
		it.Kind = NoisyBlips
		it.Evidence = told + "; " + strconv.Itoa(g.blips) +
			" cleared on their own in under 3 minutes."
	default:
		it.Kind = NoisyRecurring
		it.Evidence = told + "; it keeps coming back."
	}
	it.Advice, it.Setting = g.advice(it.Kind, wide)
	return it
}

// ackNote is the extra evidence of an acknowledgement; it is never
// what makes a failure listed or lowered.
func (g *noisyGroup) ackNote() string {
	if g.acked {
		return " It was acknowledged."
	}
	return ""
}

// advice is what to change and the YAML to paste. Fixing the workload
// always comes first. A page that lost traffic, or did not clear by
// itself, is never offered a lower setting, and a page never a
// silence.
func (g *noisyGroup) advice(kind string, wide int) (string, string) {
	fix := "Fix this workload first."
	switch {
	case g.lossy:
		return fix + " It affects traffic or something everyone " +
			"depends on, so kwatch suggests no setting.", ""
	case g.pages > 0 && kind != NoisyPagedSelfCleared:
		return fix + " Some of its pages did not clear by " +
			"themselves, so kwatch suggests no setting.", ""
	}
	sev := "normal"
	what := "to the 30-minute summary"
	if g.pages > 0 {
		sev, what = "high", "as Needs attention instead of a page"
	}
	if wide >= noisyWide && g.reason != "" {
		return fix + " The same reason was noisy on " +
				strconv.Itoa(wide) + " workloads this week. If you " +
				"accept that, you can send it " + what + " on every " +
				"workload in the cluster.",
			severitySetting(g.reason, sev)
	}
	if g.pages > 0 {
		return fix + " Nothing narrower than the cluster-wide " +
			"setting exists for a page, and one workload is not " +
			"enough to suggest it.", ""
	}
	if s := silenceSetting(g.latest.Root, g.reason); s != "" {
		return fix + " To mute only it, a silence rule limited to " +
			"its namespace and pods exists, but a silence hides it " +
			"completely.", s
	}
	return fix, ""
}

var plainYAMLKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// yamlText quotes s for YAML unless it is a plain word.
func yamlText(s string) string {
	if plainYAMLKey.MatchString(s) {
		return s
	}
	return fmt.Sprintf("%q", s)
}

// severitySetting is the severityByReason YAML that sets reason's
// severity, empty without a reason.
func severitySetting(reason, severity string) string {
	if reason == "" {
		return ""
	}
	return "severityByReason:\n  " + yamlText(reason) + ": " +
		severity + "\n"
}

// podNameSuffix is what Kubernetes appends to a workload's name to
// name its pods, so a silence matches that workload's pods and not
// another workload whose name merely starts the same way: a
// Deployment's pods carry its ReplicaSet hash and a random 5-character
// suffix, a StatefulSet's an ordinal, a CronJob's the Job's schedule
// time and a random suffix, and an indexed Job's pods an index.
var podNameSuffix = map[inventory.Kind]string{
	kube.KindPod:         "",
	kube.KindDeployment:  "-[a-z0-9]{1,10}-[a-z0-9]{5}",
	kube.KindStatefulSet: "-[0-9]+",
	kube.KindDaemonSet:   "-[a-z0-9]{5}",
	kube.KindReplicaSet:  "-[a-z0-9]{5}",
	kube.KindJob:         "-([0-9]+-)?[a-z0-9]{5}",
	kube.KindCronJob:     "-[0-9]+-[a-z0-9]{5}",
}

// silenceSetting is the narrowest silence rule for a workload: its
// namespace, its pod names and the reason; empty when the object is
// not a pod or a workload of pods, or no reason is known.
func silenceSetting(root inventory.EntityID, reason string) string {
	if reason == "" || root.Namespace == "" {
		return ""
	}
	kind := inventory.Kind(strings.ToLower(string(root.Kind)))
	suffix, ok := podNameSuffix[kind]
	if !ok {
		return ""
	}
	name := regexp.QuoteMeta(root.Name) + suffix
	return "silences:\n  - namespaces: [" + yamlText(root.Namespace) +
		"]\n    podNamePatterns: [" + yamlText("^"+name+"$") +
		"]\n    reasons: [" + yamlText(reason) + "]\n"
}
