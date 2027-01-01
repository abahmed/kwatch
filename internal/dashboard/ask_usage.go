package dashboard

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

const (
	// maxUsageRows bounds the containers one answer lists.
	maxUsageRows = 3
	// staleUsage is the age from which a reading is said with its age.
	staleUsage = 3 * time.Minute
)

var (
	memoryWords = question.Words(`\b(?:memory|mem|ram|heap|oom)\b`)
	cpuWords    = question.Words(`\b(?:cpus?|cores?|throttl\w*)\b`)
)

// use is what one question wants to know of a container.
type use struct{ memory, cpu bool }

func (q asked) wantedUse() use {
	w := use{memory: memoryWords.MatchString(q.text),
		cpu: cpuWords.MatchString(q.text)}
	if !w.memory && !w.cpu {
		return use{memory: true, cpu: true}
	}
	return w
}

// readsEvery ends a reply without a reading: kwatch may have just started,
// or the container may be younger than the last round.
const readsEvery = " now. It reads the nodes once a minute."

// metrics is the use of the subject's containers at the last reading
// (the kubelet is read every minute), or the containers of the cluster
// or a namespace that use most.
func (q asked) metrics() (string, []incident.Incident) {
	if q.subject.name != "" && volumeWords.MatchString(q.text) {
		if held := q.eachSetting(asked.volumesOf); held != "" {
			return held, nil
		}
	}
	text, about := q.readings()
	return q.unmeasured() + text, about
}

func (q asked) readings() (string, []incident.Incident) {
	want := q.wantedUse()
	open := q.open()
	about := open[:min(len(open), 1)]
	if q.subject.name == "" {
		return q.mostUsed(want), nil
	}
	rows := q.containers(about)
	if len(rows) == 0 {
		return "kwatch sees no container of " + q.subject.label() + ".",
			about
	}
	slices.SortStableFunc(rows, func(a, b ContainerRow) int {
		return compareUse(want, a, b)
	})
	var parts []string
	for _, c := range rows[:min(len(rows), maxUsageRows)] {
		if text := q.useOf(c, want); text != "" {
			parts = append(parts, c.Pod+"/"+c.Container+" "+text)
		}
	}
	if len(parts) == 0 {
		return "kwatch has no reading for " + q.subject.label() + readsEvery,
			about
	}
	text := strings.Join(parts, "; ")
	if more := len(rows) - maxUsageRows; more > 0 {
		text += "; and " + plural(more, "more containers")
	}
	return text + ".", about
}

// compareUse puts the heavier container first.
func compareUse(want use, a, b ContainerRow) int {
	if want.memory {
		return cmp.Compare(b.MemoryUsed, a.MemoryUsed)
	}
	return cmp.Compare(b.CPUUsed, a.CPUUsed)
}

// useOf words one container's use, limit and highest hour of the day.
func (q asked) useOf(c ContainerRow, want use) string {
	var parts []string
	memoryPeak, cpuPeak := q.peaks(c)
	killed := c.LastReason == reasons.OOMKilled ||
		c.StateReason == reasons.OOMKilled
	if want.memory && (killed ||
		q.reads(c, kube.AttrMemoryWorking) || memoryPeak > 0) {
		parts = append(parts, "memory "+measured(q.reads(c,
			kube.AttrMemoryWorking), c.MemoryUsed, memoryPeak, c.MemoryLimit,
			memoryAmount))
	}
	if want.cpu && (q.reads(c, kube.AttrCPUUsageMilli) || cpuPeak > 0) {
		parts = append(parts, "CPU "+measured(q.reads(c,
			kube.AttrCPUUsageMilli), c.CPUUsed, cpuPeak, c.CPULimit, cpuAmount))
	}
	if len(parts) == 0 {
		return ""
	}
	text := strings.Join(parts, ", ")
	if !c.UsageAt.IsZero() && q.now.Sub(c.UsageAt) > staleUsage {
		text += ", read at " + q.when(c.UsageAt)
	}
	if want.memory && killed {
		// The kubelet is read once a minute: a run that fills its memory
		// in seconds is never seen high.
		text += "; its last run was killed for running out of memory"
	}
	return text
}

// reads reports a container with a present reading of attr, even zero.
func (q asked) reads(c ContainerRow, attr string) bool {
	m := q.s.sources.model.Load()
	if m == nil {
		return false
	}
	_, ok := (*m).Attribute(kube.ContainerID(c.Namespace, c.Pod,
		c.Container), attr)
	return ok
}

// measured is "31 MiB of its 32 MiB limit (96%), highest in 24 hours
// 32 MiB".
func measured(
	read bool, now, peak, limit int64, word func(int64) string,
) string {
	var text string
	switch {
	case read:
		text = word(now)
	default:
		text = "not measured now"
	}
	switch {
	case limit > 0 && read:
		text += fmt.Sprintf(" of its %s limit (%d%%)", word(limit),
			now*100/limit)
	case limit > 0:
		text += ", limit " + word(limit)
	default:
		text += ", no limit"
	}
	if peak > now && (!read || word(peak) != word(now)) {
		text += ", highest in 24 hours " + word(peak)
	}
	return text
}

func memoryAmount(bytes int64) string {
	switch {
	case bytes >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(bytes)/(1<<30))
	case bytes < 1<<20:
		return "under 1 MiB"
	}
	return fmt.Sprintf("%d MiB", bytes>>20)
}

func cpuAmount(milli int64) string {
	if milli < 1 {
		return "under 1m"
	}
	if milli >= 1000 {
		return fmt.Sprintf("%.1f cores", float64(milli)/1000)
	}
	return fmt.Sprintf("%dm", milli)
}

// peaks are the highest hourly readings of the last 24 hours.
func (q asked) peaks(c ContainerRow) (memory, cpu int64) {
	source := q.s.sources.usage.Load()
	if source == nil {
		return 0, 0
	}
	for _, h := range (*source)(
		kube.ContainerID(c.Namespace, c.Pod, c.Container)) {
		memory = max(memory, int64(h.MemoryBytes))
		cpu = max(cpu, int64(h.CPUMilli))
	}
	return memory, cpu
}

var (
	// bySpace asks for namespaces, not containers.
	bySpace = question.Words(`\bnamespaces?\b`)
	// ranks asks who uses most; any other wording asks how much.
	ranks = question.Words(`\b(?:which|who|what is using|top|most|` +
		`highest|biggest|largest|heaviest|hungriest|more)\b`)
)

// mostUsed lists the containers that use most in the subject's scope.
func (q asked) mostUsed(want use) string {
	m := q.s.sources.model.Load()
	if m == nil {
		return "kwatch does not have metrics now."
	}
	attr, name, word := kube.AttrMemoryWorking, "memory", memoryAmount
	if !want.memory {
		attr, name, word = kube.AttrCPUUsageMilli, "CPU", cpuAmount
	}
	type row struct {
		id   inventory.EntityID
		used float64
	}
	var rows []row
	total, spaces := 0.0, map[string]float64{}
	for _, id := range (*m).Entities(kube.KindContainer) {
		if q.subject.namespace != "" && id.Namespace != q.subject.namespace {
			continue
		}
		if e, ok := (*m).Entity(id); ok {
			if used := number(e, attr); used > 0 {
				rows = append(rows, row{id, used})
				total += used
				spaces[id.Namespace] += used
			}
		}
	}
	if len(rows) == 0 {
		return "kwatch has no " + name + " reading for " + q.subject.label() +
			readsEvery
	}
	if q.subject.namespace == "" && bySpace.MatchString(q.text) {
		rows = rows[:0]
		for name, used := range spaces {
			rows = append(rows, row{inventory.EntityID{Name: name}, used})
		}
	}
	slices.SortFunc(rows, func(a, b row) int {
		return cmp.Or(cmp.Compare(b.used, a.used), compareEntities(a.id, b.id))
	})
	var parts []string
	for _, r := range rows[:min(len(rows), maxUsageRows)] {
		parts = append(parts, strings.TrimPrefix(
			r.id.Namespace+"/"+r.id.Name, "/")+" "+word(int64(r.used)))
	}
	if !ranks.MatchString(q.text) {
		return "The containers in " + q.subject.label() + " use " +
			word(int64(total)) + " of " + name + " together. The most: " +
			strings.Join(parts, ", ") + "."
	}
	return "Most " + name + " in " + q.subject.label() + ": " +
		strings.Join(parts, ", ") + "."
}
