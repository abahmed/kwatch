package scenarios

import (
	"strings"
	"testing"
)

// falseText is a scenario and a text its messages must not contain,
// because the text states something false or contradicts itself.
type falseText struct {
	scenario string
	bad      string
	why      string
}

var falseTexts = []falseText{
	{"hpa-metrics-outlive-recovery", "Cause now known",
		"the crash (cannot parse settings) recovered; the metrics the " +
			"autoscaler cannot read are no cause of it"},
	{"cert-manager-controller-down-pods-wait-for-secret",
		"keeps crashing because it is failing",
		"a because clause that only repeats the state"},
	{"node-local-dns-down-on-two-nodes",
		"keeps crashing because it holds the resolver address",
		"its crash is a bind error; holding the resolver address is " +
			"its effect on its callers"},
	{"csi-attacher-down-pods-wait-for-attach",
		"keeps crashing because it runs the volume attacher",
		"its crash is a lost leader election; running the attacher is " +
			"its effect on the pods"},
	{"statefulset-release-previous-fails",
		"Two of the three apps that use it are failing",
		"the three are the pods of one app"},
	{"networkpolicy-blocks-dependency",
		"Two of the three apps that use it are failing",
		"two pods of one app and one pod of another: one app fails"},
	{"one-pool-disk-pressure-evictions", "four failing apps",
		"one app fails; the three nodes are no apps"},
	{"webhook-backend-namespace-gone", "five failing apps",
		"no app fails: the five are webhook configurations"},
	{"issuer-failing-many-certificates-one-incident",
		"three failing apps", "the three are Certificates, not apps"},
	{"fit-taint-mismatch", "no node has enough cpu",
		"a node has 8 CPU free; only its taint keeps the pod off it"},
	{"fit-taint-mismatch", "the most any node has free",
		"a node has 8 CPU free; only its taint keeps the pod off it"},
	{"release-registry-unknown-authority",
		"the registry's certificate is not trusted",
		"the lead reads \"because registry X the registry's certificate\""},
	{"oom-hours-after-node-replaced", "keeps running out of memory",
		"it was killed once, after an 11-hour run"},
	{"oom-hours-after-node-replaced", "raise the memory limit",
		"one kill and no reading of its use show no need above the limit"},
	{"oom-hours-after-node-replaced", "restarts 1×/h",
		"one restart in the last hour is a restart, not a rate"},
	{"oom-short-kill-after-long-run", "Fix: raise the memory limit",
		"its runs peaked at 401Mi of 512Mi: no reading shows a need " +
			"above the limit"},
}

// TestMessagesStateNoFalseText replays scenarios whose messages once
// said something false, and checks that they no longer do.
func TestMessagesStateNoFalseText(t *testing.T) {
	t.Parallel()
	for _, c := range falseTexts {
		t.Run(c.scenario, func(t *testing.T) {
			t.Parallel()
			_, _, result := replayScenario(t, labelledDir, c.scenario)
			for i, m := range result.Messages {
				if strings.Contains(m.Note, c.bad) {
					t.Errorf("%s: message %d at %s says %q:\n%s", c.why, i,
						result.Times[i].Format("15:04:05"), c.bad, m.Note)
				}
			}
		})
	}
}

// TestWorseningNamesNoToldCrash: "is getting worse: X now crash-loops"
// must not be said of a workload an earlier message of the same thread
// already said keeps crashing.
func TestWorseningNamesNoToldCrash(t *testing.T) {
	t.Parallel()
	cases := []struct{ scenario, before, after string }{
		{"node-late-cause-after-crashes",
			"media-a in media (prod-eu-1) keeps crashing",
			"is getting worse: media-a in media"},
		{"hpa-caller-backend-found-late",
			"api in shop (prod-eu-1) has an init container fetch-model " +
				"that keeps crashing",
			"is getting worse: api now crash-loops"},
	}
	for _, c := range cases {
		t.Run(c.scenario, func(t *testing.T) {
			t.Parallel()
			_, _, result := replayScenario(t, labelledDir, c.scenario)
			told := false
			for i, m := range result.Messages {
				if told && strings.Contains(m.Note, c.after) &&
					strings.Contains(m.Note, "crash-loop") {
					t.Errorf("message %d at %s repeats a told crash as "+
						"news:\n%s", i,
						result.Times[i].Format("15:04:05"), m.Note)
				}
				told = told || strings.Contains(m.Note, c.before)
			}
		})
	}
}
