package detectors

import (
	"regexp"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/failtext"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// DefaultCallNewWorkload is how old a workload may be when its calls fail
// in every window read for that to be news: it never reached what it
// calls. An older one has lived with the failure.
const DefaultCallNewWorkload = 30 * time.Minute

// LogCallsFailing detects a workload with every replica Ready whose log,
// sampled in several windows over a while, keeps reporting calls that
// time out or are refused (kube.AttrLogCallLine). Kubernetes has nothing
// to say about such pods; the finding states only what the log said and
// leaves the cause to the root-cause engine.
type LogCallsFailing struct{}

// Name implements detection.Detector.
func (LogCallsFailing) Name() string { return "log-calls-failing" }

// Kinds implements detection.Detector.
func (LogCallsFailing) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindDeployment, kube.KindStatefulSet,
		kube.KindDaemonSet}
}

// Detect implements detection.Detector.
func (LogCallsFailing) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	line := text(e, kube.AttrLogCallLine)
	if line == "" || !servingFully(e) || livesWithIt(e) ||
		flag(e, kube.AttrLogCallWarned) && !namesServiceAddress(ctx, line) {
		return nil
	}
	calls := failingCalls(line)
	missing := text(e, kube.AttrLogCallMissing)
	if missing == "" {
		missing = calledMissing(ctx, e.ID, line)
	}
	if missing != "" {
		if !settingNamesMissing(ctx, e.ID, missing) {
			return nil
		}
		name, _, _ := strings.Cut(missing, ".")
		calls = "calls to Service " + name + ", which does not exist"
	}
	return []detection.Finding{{
		Reason: reasons.LogCallsFailing, Severity: detection.Warning,
		Since:   timestamp(e, kube.AttrLogCallSince),
		Summary: "its log keeps reporting " + calls,
		Evidence: []detection.Evidence{
			{Label: detection.EvidenceLogLine, Value: line},
		},
	}}
}

// callWords say how the calls of a line fail, most telling first.
var callWords = []struct {
	line  *regexp.Regexp
	words string
}{
	{regexp.MustCompile(failtext.DiskFailed),
		"reads or writes of files that fail or take too long"},
	{regexp.MustCompile(failtext.StoreReadOnly),
		"that its database is read-only"},
	{regexp.MustCompile(failtext.StoreFull),
		"that its database takes no more connections"},
	{regexp.MustCompile(failtext.StoreNoMemory + `|` +
		failtext.StoreCannotSave),
		"that its cache takes no writes"},
	{regexp.MustCompile(failtext.StoreReplicaCut),
		"that its cache lost its primary"},
	{regexp.MustCompile(failtext.StoreBlocksPublish),
		"that its message queue holds it back"},
	{regexp.MustCompile(failtext.StoreFewReplicas + `|` +
		failtext.StoreNoLeader),
		"that its message queue misses brokers"},
	{regexp.MustCompile(failtext.LookupFailed), "names it cannot look up"},
	{regexp.MustCompile(failtext.NoInstance),
		"that a service it calls has no running instance"},
	{regexp.MustCompile(failtext.Erring),
		"calls that are answered with errors"},
}

func failingCalls(line string) string {
	lower := strings.ToLower(line)
	for _, w := range callWords {
		if w.line.MatchString(lower) {
			return w.words
		}
	}
	return "calls that time out or are refused"
}

// livesWithIt reports calls that failed in every window read of a workload
// that ran for a while before the first one.
func livesWithIt(e inventory.Entity) bool {
	if !flag(e, kube.AttrLogCallFromStart) {
		return false
	}
	created := timestamp(e, kube.AttrCreated)
	return created.IsZero() || timestamp(e, kube.AttrLogCallSince).
		Sub(created) > DefaultCallNewWorkload
}

// calledAddress is an IPv4 address with a port in a log line.
var calledAddress = regexp.MustCompile(`\b(\d+\.\d+\.\d+\.\d+):\d+\b`)

// namesServiceAddress reports a line that names the address of a Service
// of this cluster. A refusal there is a fault here even when the caller
// only warns; one of anything else may be an optional extra nobody
// installed.
func namesServiceAddress(ctx detection.Context, line string) bool {
	called := map[string]bool{}
	for _, m := range calledAddress.FindAllStringSubmatch(line, -1) {
		called[m[1]] = true
	}
	if len(called) == 0 || !ctx.Synced(kube.KindService) {
		return false
	}
	for _, id := range ctx.Model.Entities(kube.KindService) {
		service, ok := ctx.Model.Entity(id)
		if ok && called[text(service, kube.AttrClusterIP)] {
			return true
		}
	}
	return false
}
