package investigate

import (
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	failedJob  = inventory.CoreID(kube.KindJob, "ci", "hook-1")
	jobPod     = inventory.CoreID(kube.KindPod, "ci", "hook-1-x")
	jobMain    = kube.ContainerID("ci", "hook-1-x", "main")
	keptOutput = []string{"cloning repo", "fatal: authentication failed"}
)

// keptFrom serves the lines kept for jobMain when its failure was seen.
func keptFrom(at time.Time) func(
	inventory.EntityID, time.Time,
) []kube.KeptLog {
	return func(pod inventory.EntityID, _ time.Time) []kube.KeptLog {
		if pod != jobPod {
			return nil
		}
		return []kube.KeptLog{{Container: jobMain, At: at,
			Lines: keptOutput}}
	}
}

func goneTail() LogTail {
	return tailOf(nil, apierrors.NewNotFound(
		schema.GroupResource{Resource: "pods"}, jobPod.Name))
}

// A failed Job's pod deleted before the investigation still shows the
// lines read when its failure was seen.
func TestInvestigateLogsShowKeptLinesOfADeletedPod(t *testing.T) {
	read := investigatedAt.Add(-time.Minute)
	s := Sources{Model: testModel(t, observed(failedJob, nil)),
		Tail: goneTail(), Kept: keptFrom(read)}
	p := incidentOf(failedJob, finding(jobPod, "PodFailed"))

	_, r := planAndRun(t, s, p)

	logs := sectionsOf(r, incident.CheckLogs)
	if len(logs) != 1 || logs[0].Status != incident.SectionOK ||
		logs[0].Subject != jobMain.Name || logs[0].Run != "current" ||
		len(logs[0].Lines) != 2 || len(logs[0].Matched) != 1 {
		t.Fatalf("log sections = %+v", logs)
	}
}

// A container the model still has but whose log is gone shows the kept
// lines in place of an empty read; a live read wins over them.
func TestInvestigateLogsPreferTheLiveRead(t *testing.T) {
	model := testModel(t, observed(failedJob, nil), observed(jobPod, nil),
		observed(jobMain, nil), related(jobMain, inventory.PartOf, jobPod))
	p := incidentOf(failedJob, finding(jobPod, "PodFailed"))
	kept := keptFrom(investigatedAt)

	_, gone := planAndRun(t, Sources{Model: model, Tail: goneTail(),
		Kept: kept}, p)
	_, live := planAndRun(t, Sources{Model: model,
		Tail: tailOf([]string{"live line"}, nil), Kept: kept}, p)

	if logs := sectionsOf(gone, incident.CheckLogs); len(logs) != 1 ||
		len(logs[0].Lines) != 2 {
		t.Fatalf("gone: log sections = %+v", logs)
	}
	if logs := sectionsOf(live, incident.CheckLogs); len(logs) != 1 ||
		logs[0].Lines[0] != "live line" {
		t.Fatalf("live: log sections = %+v", logs)
	}
}
