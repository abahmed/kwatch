package investigate

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

// maxObservedPods bounds the pods one metric check queries.
const maxObservedPods = 2

// metricRead is one range query shaped by data: which window, which
// step, how to build the query and how to word what it found.
type metricRead struct {
	check, title string
	window, step time.Duration
	// query builds the PromQL of one pod.
	query func(ns, pod string) string
	// facts words one series; an empty label means nothing to say.
	facts func(observe.Series, observe.Summary, inventory.Reader,
		podRef) (label, value string)
	// applies and pods choose the incidents and the pods to read.
	applies func(incident.Incident, inventory.Reader) bool
	pods    func(incident.Incident, inventory.Reader) []podRef
}

// podRef names a pod, which the model may no longer hold.
type podRef struct{ ns, pod string }

// metricReads are the Prometheus-backed checks. Only standard cAdvisor,
// kube-state-metrics and kubelet metric names are used.
var metricReads = []metricRead{
	{check: incident.CheckMetricsMemory, title: "Memory, from metrics",
		window: time.Hour, step: time.Minute,
		query: func(ns, pod string) string {
			return "max by (container)(container_memory_working_set_bytes" +
				containerSelector(ns, pod) + ")"
		},
		facts: memoryFact, applies: killedForMemory, pods: killedPods},
	{check: incident.CheckMetricsThrottle,
		title:  "CPU throttling, from metrics",
		window: 30 * time.Minute, step: 30 * time.Second,
		query: func(ns, pod string) string {
			sel := containerSelector(ns, pod) + "[2m]"
			return "sum by (container)(rate(" +
				"container_cpu_cfs_throttled_periods_total" + sel + ")) / " +
				"sum by (container)(rate(" +
				"container_cpu_cfs_periods_total" + sel + "))"
		},
		facts: throttleFact, applies: crashOrProbe, pods: memberPodRefs},
	{check: incident.CheckMetricsVolume, title: "Volume use, from metrics",
		window: 6 * time.Hour, step: 5 * time.Minute,
		query: func(ns, claim string) string {
			sel := "{namespace=" + observe.QuoteLabel(ns) +
				",persistentvolumeclaim=" + observe.QuoteLabel(claim) + "}"
			return "max by (persistentvolumeclaim)(" +
				"kubelet_volume_stats_used_bytes" + sel + ") / " +
				"max by (persistentvolumeclaim)(" +
				"kubelet_volume_stats_capacity_bytes" + sel + ")"
		},
		facts: volumeFact, applies: volumeFull, pods: claimRefs},
}

// containerSelector selects the containers of a pod, without the pod
// cgroup and the pause container.
func containerSelector(ns, pod string) string {
	return "{namespace=" + observe.QuoteLabel(ns) + ",pod=" +
		observe.QuoteLabel(pod) + `,container!="",container!="POD"}`
}

// metricChecks are the checks of metricReads that apply to p.
func metricChecks(s Sources, p incident.Incident) []check {
	if s.Metrics == nil {
		return nil
	}
	var out []check
	for _, m := range metricReads {
		if m.applies(p, s.Model) {
			out = append(out, check{name: m.check, title: m.title,
				budget: apiReadBudget, quiet: true,
				applies: m.applies, read: m.read})
		}
	}
	return out
}

// read queries every pod of the check and words what moved. A query
// that fails or finds nothing adds nothing.
func (m metricRead) read(
	ctx context.Context, s Sources, p incident.Incident,
) []incident.Section {
	end := windowEnd(s, p)
	if end.IsZero() {
		return nil
	}
	var out []incident.Section
	pods := m.pods(p, s.Model)
	for i := 0; i < len(pods) && i < maxObservedPods; i++ {
		ref := pods[i]
		series, err := s.Metrics(ctx, m.query(ref.ns, ref.pod),
			end.Add(-m.window), end, m.step)
		if err != nil {
			noteBackendFailure("metrics", err)
			continue
		}
		sec := newSection(ref.pod)
		for _, one := range sortedSeries(series) {
			if sum, ok := observe.Summarize(one.Points); ok {
				label, value := m.facts(one, sum, s.Model, ref)
				sec.fact(label, value)
			}
		}
		if len(sec.Facts) > 0 {
			sec.fact("Window", windowText(end, m.window))
			out = append(out, sec.done())
		}
	}
	return out
}

// windowEnd is when the incident opened, or now when that is not known.
func windowEnd(s Sources, p incident.Incident) time.Time {
	if !p.Opened.IsZero() {
		return p.Opened
	}
	if s.Now != nil {
		return s.Now()
	}
	return time.Time{}
}

// windowText says which stretch of time the facts cover.
func windowText(end time.Time, window time.Duration) string {
	return fmt.Sprintf("%s before %s UTC", durationText(window),
		clockText(end))
}

func clockText(t time.Time) string { return t.UTC().Format("15:04") }

func sortedSeries(in []observe.Series) []observe.Series {
	out := append([]observe.Series(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].Labels["container"]+out[i].Labels["persistentvolumeclaim"] <
			out[j].Labels["container"]+out[j].Labels["persistentvolumeclaim"]
	})
	return out
}

// memoryFact words a container's working set over the window: how it
// moved, not what comes next.
func memoryFact(
	s observe.Series, sum observe.Summary, model inventory.Reader,
	ref podRef,
) (string, string) {
	name := s.Labels["container"]
	parts := []string{"from " + humanMemory(sum.First),
		"peak " + humanMemory(sum.Peak) + " at " + clockText(sum.PeakAt),
		humanMemory(sum.Last) + " at the end"}
	if limit := containerLimit(model, ref, name); limit != "" {
		parts = append(parts, "limit "+limit)
	}
	return name + ": working set", strings.Join(parts, ", ") +
		"; " + shapeText(sum, humanMemory)
}

// containerLimit is the memory limit the model holds, as it was written.
func containerLimit(
	model inventory.Reader, ref podRef, container string,
) string {
	e, ok := model.Entity(kube.ContainerID(ref.ns, ref.pod, container))
	if !ok {
		return ""
	}
	return textOf(e, kube.AttrMemoryLimit)
}

// shapeText words how a series moved.
func shapeText(sum observe.Summary, format func(float64) string) string {
	switch sum.Shape {
	case observe.ShapeFlat:
		return "flat"
	case observe.ShapeJump:
		return "jumped by " + format(sum.JumpBy) + " at " +
			clockText(sum.JumpAt)
	case observe.ShapeClimb:
		return "rose through most of the window"
	}
	return "went up and down"
}

// minThrottle is the peak ratio below which throttling is not worth a
// line.
const minThrottle = 0.05

// throttleFact words a container's throttled share of CPU periods; a
// container that was barely throttled says nothing.
func throttleFact(
	s observe.Series, sum observe.Summary, _ inventory.Reader, _ podRef,
) (string, string) {
	if sum.Peak < minThrottle {
		return "", ""
	}
	return s.Labels["container"] + ": throttled periods", fmt.Sprintf(
		"peak %s at %s, %s at the end", percent(sum.Peak),
		clockText(sum.PeakAt), percent(sum.Last))
}

// volumeFact words a claim's used share of capacity.
func volumeFact(
	s observe.Series, sum observe.Summary, _ inventory.Reader, _ podRef,
) (string, string) {
	return s.Labels["persistentvolumeclaim"] + ": used", fmt.Sprintf(
		"from %s to %s; %s", percent(sum.First), percent(sum.Last),
		shapeText(sum, percent))
}

func percent(ratio float64) string { return fmt.Sprintf("%.0f%%", ratio*100) }

func killedForMemory(p incident.Incident, _ inventory.Reader) bool {
	return len(killedPods(p, nil)) > 0
}

// killedPods are the pods of members killed or evicted for memory. An
// eviction for disk or ephemeral storage says nothing of memory.
func killedPods(p incident.Incident, _ inventory.Reader) []podRef {
	return refsOf(p, func(m detection.Finding) bool {
		return m.Reason == reasons.OOMKilled || memoryEvicted(m)
	})
}

// memoryEvicted reports an eviction the finding words as memory: the
// node was low on memory, or the finding names the kind of OOM.
func memoryEvicted(m detection.Finding) bool {
	return m.Reason == reasons.Evicted &&
		(evidenceValue(m, detection.EvidenceOOMKind) != "" ||
			strings.Contains(evidenceValue(m, "message"),
				"low on resource: memory"))
}

// memberPodRefs are the pods of every member.
func memberPodRefs(p incident.Incident, _ inventory.Reader) []podRef {
	return refsOf(p, func(detection.Finding) bool { return true })
}

// refsOf are the pods of the members that match, once each, in the
// order of sortedMembers.
func refsOf(
	p incident.Incident, match func(detection.Finding) bool,
) []podRef {
	var out []podRef
	seen := map[podRef]bool{}
	for _, m := range sortedMembers(p) {
		ref, ok := refOf(m.Entity)
		if ok && match(m) && !seen[ref] {
			seen[ref] = true
			out = append(out, ref)
		}
	}
	return out
}

// refOf is the pod of a pod or container entity.
func refOf(id inventory.EntityID) (podRef, bool) {
	switch id.Kind {
	case kube.KindPod:
		return podRef{id.Namespace, id.Name}, true
	case kube.KindContainer:
		pod, _ := splitName(id.Name)
		return podRef{id.Namespace, pod}, pod != ""
	}
	return podRef{}, false
}

// crashOrProbe: a crash or a failing probe, where CPU starvation is a
// cause worth ruling in or out.
func crashOrProbe(p incident.Incident, _ inventory.Reader) bool {
	return hasMode(p, crashModes) || hasMode(p, probeModes)
}

var volumeFullModes = []detection.Mode{detection.ModeVolume,
	detection.ModeFilesystem, detection.ModeDisk}

func volumeFull(p incident.Incident, model inventory.Reader) bool {
	return hasMode(p, volumeFullModes) && len(claimsOf(model, p)) > 0
}

// claimRefs are the claims of the incident; podRef holds the namespace
// and the claim name.
func claimRefs(p incident.Incident, model inventory.Reader) []podRef {
	var out []podRef
	for _, c := range claimsOf(model, p) {
		out = append(out, podRef{c.Namespace, c.Name})
	}
	return out
}

// durationText words a duration without the zero units Go prints:
// "1h", "30m", "1h30m".
func durationText(d time.Duration) string {
	text := d.String()
	if strings.HasSuffix(text, "m0s") {
		text = strings.TrimSuffix(text, "0s")
	}
	if strings.HasSuffix(text, "h0m") {
		text = strings.TrimSuffix(text, "0m")
	}
	return text
}
