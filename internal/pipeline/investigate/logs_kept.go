package investigate

import (
	"context"
	"time"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// podLogs reads the runs of pod's containers. A container whose live
// read found nothing shows instead the lines kept when its failure was
// seen (kube.LogKeep), and so does a container the model no longer has:
// a failed Job's pod is often deleted before the investigation runs.
func podLogs(
	ctx context.Context, s Sources, p incident.Incident,
	pod inventory.EntityID,
) []incident.Section {
	kept := keptLogs(s, pod)
	used := map[inventory.EntityID]bool{}
	var out []incident.Section
	containers := containersOf(s.Model, p, pod)
	for _, c := range containers {
		var runs []incident.Section
		for _, previous := range runsOf(s.Model, c) {
			runs = append(runs, readTail(ctx, s, c, previous))
		}
		if l, ok := keptFor(kept, c); ok && !readAny(runs) {
			runs = []incident.Section{keptSection(s.Model, l)}
		}
		used[c] = true
		out = append(out, runs...)
	}
	for _, l := range kept {
		if len(containers) >= maxReportContainers {
			break
		}
		if !used[l.Container] {
			containers = append(containers, l.Container)
			out = append(out, keptSection(s.Model, l))
		}
	}
	return out
}

// keptLogs are the kept lines of pod's containers; none without a keep.
func keptLogs(s Sources, pod inventory.EntityID) []kube.KeptLog {
	if s.Kept == nil {
		return nil
	}
	var now time.Time
	if s.Now != nil {
		now = s.Now()
	}
	return s.Kept(pod, now)
}

func keptFor(
	kept []kube.KeptLog, c inventory.EntityID,
) (kube.KeptLog, bool) {
	for _, l := range kept {
		if l.Container == c {
			return l, true
		}
	}
	return kube.KeptLog{}, false
}

// readAny reports a run whose live read returned lines.
func readAny(runs []incident.Section) bool {
	for _, r := range runs {
		if len(r.Lines) > 0 {
			return true
		}
	}
	return false
}

// keptSection shows kept lines like a live read, with when they were
// read.
func keptSection(
	model inventory.Reader, l kube.KeptLog,
) incident.Section {
	sec := newSection(l.Container.Name)
	sec.Run = "current"
	if l.Previous {
		sec.Run = "previous"
	}
	sec.fact("Read when the failure was seen",
		l.At.UTC().Format(time.RFC3339))
	for _, line := range l.Lines {
		sec.line(line, matchesError(model, l.Container, line))
	}
	return sec.done()
}
