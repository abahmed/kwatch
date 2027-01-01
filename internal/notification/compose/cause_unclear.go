package compose

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// unclearSentences follow the lead when no cause reached the confidence
// floor although the failure could have one upstream: the root is the
// failing object itself and candidates outside it were weighed and
// dropped. Without a root finding checkedSentences speak instead, and
// a cause, however hedged, is a cause. It stays silent when the root's
// own finding carries evidence (namesOwnReason): the lead already says
// why the object fails, and "not clear yet" would contradict it.
func unclearSentences(f caseFacts) []sentence {
	p := f.p
	own := rootFinding(p, f.members)
	if p.Cause != nil || f.possible != nil || !p.CauseUnclear ||
		toldCause(f) || readCause(f) || own == nil ||
		oversizedSentence(f) != nil ||
		namesOwnReason(*own) {
		return nil
	}
	return []sentence{{part: partCause, text: "The cause is not clear yet."}}
}

// namesOwnReason reports a finding that carries the observations of
// its own failure (a finalizer that holds a deletion, a condition
// reason, a missing class): the lead sentence then tells the reason, so
// no sentence says the cause is unknown. A finding with no evidence
// states only that something is wrong, and the cause stays unclear.
func namesOwnReason(own detection.Finding) bool {
	return len(own.Evidence) > 0
}

// checkedWords name, for a reader, what an upstream kind is to the
// failing workload. Kinds not listed are not worth a word: owners are
// the workload itself, and a zone is said through its node.
var checkedWords = map[inventory.Kind]string{
	kube.KindNode:                "node",
	kube.KindImage:               "image",
	kube.KindRegistry:            "registry",
	kube.KindConfigMap:           "configuration",
	kube.KindSecret:              "configuration",
	kube.KindPVC:                 "volumes",
	kube.KindPV:                  "volumes",
	kube.KindAccount:             "service account",
	kube.KindService:             "services",
	explain.KindExternalEndpoint: "dependencies",
}

// checkedSentences follow a lead that has no cause and no finding of
// the root's own: a workload failing without anything outside it to
// blame. Instead of leaving the reader with no cause, they say what was
// checked and found healthy and unchanged. The quoted output and the
// exit facts that follow are then the strongest leads. They say what
// points to a cause, not that nothing explains the failure: the checks
// cover the upstream kinds the solver reached, and a candidate it weighed
// and dropped (CauseUnclear) or could not see (Unverified) is not ruled
// out. A group of leftovers has its cause in its lead: what was removed.
func checkedSentences(f caseFacts) []sentence {
	p := f.p
	if p.Cause != nil || f.possible != nil ||
		rootFinding(p, f.members) != nil && !gaveUpOnly(f) ||
		onlyAdvisory(f.members) || p.LeftoverObjects() >= 2 {
		return nil
	}
	if oversizedSentence(f) != nil {
		return nil
	}
	recent := append(exitSentences(f), recentChangeSentence(f)...)
	if !checkedSaysMore(f) {
		return recent
	}
	if text, ok := timeoutSentence(f); ok {
		return append([]sentence{{part: partCause, text: text}}, recent...)
	}
	if ownStateKnown(f) {
		return recent
	}
	next := "."
	if lookAtTheApp(f, len(recentChangeSentence(f)) > 0) {
		subject := "the app"
		if f.ok {
			subject = helperSubject(f.lead.Summary)
		}
		next = ", so look at " + subject + " itself."
	}
	var out []sentence
	if text := outsideClear(f, next); text != "" {
		out = append(out, sentence{part: partCause, text: text})
	}
	if exit, ok := podsExit(f); ok {
		out = append(out, sentence{part: partCause, weight: 1,
			text: "Its pods " + exit + "."})
	}
	return append(out, recent...)
}

// outsideClear says that nothing outside the failing object explains it,
// with what was checked; next ends the sentence. It is "" when nothing is
// left to say.
func outsideClear(f caseFacts, next string) string {
	lead, none := "Cause not found yet: ", "nothing outside it points to one"
	if readCause(f) {
		// A likely cause is told before: this line only rules out the
		// outside.
		lead, none = "", "Nothing outside it points elsewhere"
	}
	return checkedClause(f.p, lead, none, next)
}

// checkedClause says what was checked and found healthy and unchanged,
// else that nothing outside the failing object points to a cause. A
// checked kind that is not fine (incident.HealthyChecked, such as the
// registry of an image that fails to pull) does point outside: the
// clause then names only the healthy kinds, never says "nothing
// outside", and sends no one to look at the app itself. It is "" when
// nothing is left to say.
func checkedClause(p incident.Incident, lead, none, next string) string {
	words, unwell := healthyWords(p)
	if len(words) == 0 {
		switch {
		case !unwell:
			return lead + none + next
		case lead == "":
			return ""
		}
		return strings.TrimSuffix(lead, ": ") + "."
	}
	if unwell {
		next = "."
	}
	text := lead + "its " + joinWords(words) + " " +
		verb(len(words), "is", "are") + " healthy and unchanged" + next
	if lead == "" {
		text = "Its" + text[3:]
	}
	return text
}

// healthyWords words the checked kinds that are fine, leaving out a word
// that also stands for a kind that is not (ConfigMaps and Secrets share
// "configuration"), and reports whether a checked kind outside the app
// is not fine. A failing kind without a word (the app's own pods and
// containers) is the failure itself, not a lead outside it.
func healthyWords(p incident.Incident) ([]string, bool) {
	healthy := incident.HealthyChecked(p)
	var unwell []string
	for _, kind := range p.Checked {
		if !slices.Contains(healthy, kind) {
			unwell = append(unwell, kind)
		}
	}
	sick := checkedWordsFor(unwell)
	var out []string
	for _, word := range checkedWordsFor(healthy) {
		if !slices.Contains(sick, word) {
			out = append(out, word)
		}
	}
	return out, len(sick) > 0
}

// checkedSaysMore reports a message the "Cause not found yet" sentence
// adds to. It says nothing when the message names a cause or where to
// fix it already: a node that killed the pods, a caused-by line, a fix
// place, a CPU the image is not built for. Nor for a node: what was
// checked around a node is not what a reader of a node alert looks at.
func checkedSaysMore(f caseFacts) bool {
	if _, _, byNode := nodeKill(f.members); byNode {
		return false
	}
	if toldCause(f) || f.p.Root.Kind == kube.KindNode {
		return false
	}
	if _, ok := f.fixPlace(); ok {
		return false
	}
	_, arch := archLead(f)
	return !arch
}

// appModes are the lead modes whose failure is the app's own when
// nothing outside it points to a cause: it crashes, exits, errors,
// restarts or fails its probes.
var appModes = []detection.Mode{detection.ModeCrashLoop,
	detection.ModeError, detection.ModeRestarting, detection.ModeProbe,
	detection.ModeExit}

// lookAtTheApp reports a failure whose next place to look is the app
// itself: a workload whose lead is one of appModes, with nothing kwatch
// could not see (Unverified) and no recent change (changed) to look at first.
func lookAtTheApp(f caseFacts, changed bool) bool {
	p := f.p
	if changed || len(p.Unverified) > 0 {
		return false
	}
	if !isWorkloadKind(p.Root.Kind) && p.Root.Kind != kube.KindPod {
		return false
	}
	mode := p.Mode
	if f.ok {
		mode = findingMode(f.lead)
	}
	for _, m := range appModes {
		if mode == m || strings.HasPrefix(string(mode), string(m)+".") {
			return true
		}
	}
	return false
}

// onlyAdvisory reports members that are all configuration risks: there
// is no failure to explain.
func onlyAdvisory(members []detection.Finding) bool {
	for _, m := range members {
		if !m.Advisory {
			return false
		}
	}
	return len(members) > 0
}

// checkedWordsFor words the checked kinds, each word once, in the
// kinds' sorted order.
func checkedWordsFor(kinds []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, kind := range kinds {
		word, ok := checkedWords[inventory.Kind(kind)]
		if !ok || seen[word] {
			continue
		}
		seen[word] = true
		out = append(out, word)
	}
	return out
}

// gaveUpOnly reports a root whose only findings of its own say it gave
// up after its pods failed (a Job past its backoff limit). That is the
// outcome of the pods' failures, not a cause of them: the cause is
// still not found, and the message says what was checked.
func gaveUpOnly(f caseFacts) bool {
	own, other := false, false
	for _, m := range failing(f.members) {
		if m.Entity != f.p.Root {
			other = true
			continue
		}
		if m.Reason != reasons.JobBackoffLimitExceeded &&
			m.Reason != reasons.JobFailed {
			return false
		}
		own = true
	}
	return own && other
}

// podsExit is how the pods of a root that gave up ended, when they all
// ended the same way: "exited with code 1". Without it the message of a
// Job past its backoff limit would not say how its pods failed.
func podsExit(f caseFacts) (string, bool) {
	if !gaveUpOnly(f) {
		return "", false
	}
	exit := ""
	for _, m := range failing(f.members) {
		rest, ok := strings.CutPrefix(m.Summary, "Container ")
		if m.Entity.Kind != kube.KindContainer || !ok {
			continue
		}
		if exit != "" && rest != exit {
			return "", false
		}
		exit = rest
	}
	return exit, exit != ""
}
