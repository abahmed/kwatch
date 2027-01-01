package dashboard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

type logRun struct {
	lines []string
	err   error
}

// liveServer has one container per workload with attrs on name's, and
// answers log reads from current and previous.
func liveServer(
	t *testing.T, kind, name string, attrs map[string]inventory.Value,
	current, previous logRun,
) *Server {
	s := askServer(t, sure(kind))
	tm := askModel(t)
	tm.observe(inventory.CoreID(kube.KindContainer, "shop",
		name+"-1-x/app"), attrs)
	s.SetModel(tm.m)
	s.SetLiveLogs(func(_ context.Context, id inventory.EntityID,
		old bool,
	) ([]string, error) {
		if id.Name != name+"-1-x/app" {
			t.Errorf("read %s", id)
		}
		if old {
			return previous.lines, previous.err
		}
		return current.lines, current.err
	})
	return s
}

func TestAskReadsTheLogOfAHealthyWorkload(t *testing.T) {
	s := liveServer(t, "logs", "web", map[string]inventory.Value{
		kube.AttrState: inventory.Text("running")},
		logRun{lines: []string{"GET / 200", "ERROR db timeout"}}, logRun{})
	got := askQuestion(t, s, "show logs of web")
	wantAnswer(t, got, "Last lines of container app of pod shop/web-1-x:")
	if !slices.Equal(got.Lines, []string{"GET / 200", "ERROR db timeout"}) {
		t.Errorf("lines %q", got.Lines)
	}
	got = askQuestion(t, s, "show the errors of web")
	wantAnswer(t, got, "Last errors of container app")
	if !slices.Equal(got.Lines, []string{"ERROR db timeout"}) {
		t.Errorf("lines %q", got.Lines)
	}
}

func TestAskReadsTheRunThatCrashed(t *testing.T) {
	s := liveServer(t, "logs", "web", map[string]inventory.Value{
		kube.AttrState:    inventory.Text("waiting"),
		kube.AttrRestarts: inventory.Number(4)},
		logRun{lines: []string{"starting"}},
		logRun{lines: []string{"FATAL no config"}})
	got := askQuestion(t, s, "logs of web")
	wantAnswer(t, got, "from the run before its last restart")
	if !slices.Equal(got.Lines, []string{"FATAL no config"}) {
		t.Errorf("lines %q", got.Lines)
	}
}

func TestAskSaysWhyThereIsNoLog(t *testing.T) {
	running := map[string]inventory.Value{
		kube.AttrState: inventory.Text("running")}
	denied := apierrors.NewForbidden(corev1.Resource("pods/log"), "x", nil)
	for name, c := range map[string]struct {
		attrs map[string]inventory.Value
		run   logRun
		want  string
	}{
		"forbidden": {running, logRun{err: denied},
			"kwatch is not allowed to read pod logs"},
		"failed": {running, logRun{err: errors.New("secret detail")},
			"kwatch could not read the log"},
		"silent":  {running, logRun{}, "has printed nothing"},
		"no node": {nil, logRun{}, "shop/web-1-x has not started."},
		"waiting": {map[string]inventory.Value{
			kube.AttrState:       inventory.Text("waiting"),
			kube.AttrStateReason: inventory.Text("ErrImagePull")},
			logRun{}, "has not started (ErrImagePull)."},
	} {
		t.Run(name, func(t *testing.T) {
			s := liveServer(t, "logs", "web", c.attrs, c.run, logRun{})
			got := askQuestion(t, s, "logs of web")
			wantAnswer(t, got, c.want)
			if len(got.Lines) > 0 ||
				strings.Contains(got.Answer, "secret detail") {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestAskReadsNoLiveLogForThePast(t *testing.T) {
	s := liveServer(t, "logs", "web", map[string]inventory.Value{
		kube.AttrState: inventory.Text("running")},
		logRun{lines: []string{"now"}}, logRun{})
	if got := askQuestion(t, s, "logs of web yesterday"); len(got.Lines) > 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAskSaysTheUseOfAWorkload(t *testing.T) {
	s := liveServer(t, "metrics", "web", map[string]inventory.Value{
		kube.AttrMemoryWorking: inventory.Number(24 << 20),
		kube.AttrMemoryLimit:   inventory.Number(32 << 20),
		kube.AttrCPUUsageMilli: inventory.Number(150)}, logRun{}, logRun{})
	s.SetUsageHours(func(inventory.EntityID) []kube.UsageHour {
		return []kube.UsageHour{{MemoryBytes: 31 << 20, CPUMilli: 90}}
	})
	for q, want := range map[string]string{
		"how much memory does web use": "web-1-x/app memory 24 MiB of its " +
			"32 MiB limit (75%), highest in 24 hours 31 MiB",
		"cpu of web":                           "web-1-x/app CPU 150m, no limit",
		"which namespace uses the most memory": "Most memory in the cluster: shop ",
		"memory usage of the cluster":          "The containers in the cluster use ",
		"which pod uses the most memory": "Most memory in the cluster: " +
			"shop/web-1-x/app 24 MiB.",
	} {
		wantAnswer(t, askQuestion(t, s, q), want)
	}
	if got := askQuestion(t, s, "cpu of web"); strings.Contains(
		got.Answer, "memory") {
		t.Errorf("got %q", got.Answer)
	}
}

func TestAskSaysALowReadingAndAnOutOfMemoryKill(t *testing.T) {
	s := liveServer(t, "metrics", "web", map[string]inventory.Value{
		kube.AttrMemoryWorking: inventory.Number(1 << 10),
		kube.AttrMemoryLimit:   inventory.Number(32 << 20),
		kube.AttrLastReason:    inventory.Text("OOMKilled"),
		kube.AttrCPUUsageMilli: inventory.Number(0)}, logRun{}, logRun{})
	wantAnswer(t, askQuestion(t, s, "cpu of web"), "CPU under 1m")
	wantAnswer(t, askQuestion(t, s, "memory of web"),
		"memory under 1 MiB of its 32 MiB limit",
		"its last run was killed for running out of memory")
}

func TestAskFindsErrorsInANamedLog(t *testing.T) {
	s := liveServer(t, "problems", "web", map[string]inventory.Value{
		kube.AttrState: inventory.Text("running")},
		logRun{lines: []string{"ok", "ERROR a", "ERROR a"}}, logRun{})
	s.SetQuestions(rulesOnly())
	got := askQuestion(t, s, "any errors in the web logs")
	if !slices.Equal(got.Lines, []string{"ERROR a (2 times)"}) {
		t.Errorf("got %+v", got)
	}
}

func TestAskSaysAnOutOfMemoryKillWithoutAReading(t *testing.T) {
	s := liveServer(t, "metrics", "web", map[string]inventory.Value{
		kube.AttrMemoryLimit: inventory.Number(32 << 20),
		kube.AttrLastReason:  inventory.Text("OOMKilled")},
		logRun{}, logRun{})
	wantAnswer(t, askQuestion(t, s, "memory of web"),
		"memory not measured now, limit 32 MiB; its last run was killed")
}

func TestAskTellsAFigureOrItsProblem(t *testing.T) {
	attrs := map[string]inventory.Value{
		kube.AttrMemoryWorking: inventory.Number(30 << 20),
		kube.AttrMemoryLimit:   inventory.Number(32 << 20)}
	server := func(kind, also, name string) *Server {
		s := liveServer(t, kind, name, attrs, logRun{}, logRun{})
		s.SetQuestions(fixedReader{question.Kind{Name: kind, Next: also,
			Also: also, Lead: .3}})
		return s
	}
	got := askQuestion(t, server("metrics", "problems", "web"),
		"memory spikes on web?")
	wantAnswer(t, got, "memory 30 MiB of its 32 MiB limit (93%)")
	if strings.Contains(got.Answer, "No problem is open") {
		t.Errorf("tells more than the figure: %q", got.Answer)
	}
	got = askQuestion(t, server("metrics", "problems", "web"),
		"memory of web, and is it healthy")
	wantAnswer(t, got, "memory 30 MiB of its 32 MiB limit (93%)")
	wantAnswer(t, got, "No problem is open for shop/web.")

	got = askQuestion(t, server("problems", "metrics", "api"),
		"why is api out of memory")
	wantAnswer(t, got, "api in shop keeps crashing. It started at")
	if strings.Contains(got.Answer, "30 MiB") {
		t.Errorf("tells the figure too: %q", got.Answer)
	}
	if len(got.Links) == 0 {
		t.Error("the issue is not linked")
	}

	// A plain figure gets the figure alone.
	got = askQuestion(t, liveServer(t, "metrics", "web", attrs, logRun{},
		logRun{}), "memory of web")
	if strings.Contains(got.Answer, "No problem is open") {
		t.Errorf("a plain figure also says %q", got.Answer)
	}
}

func TestAskSaysWhichFigureItDoesNotMeasure(t *testing.T) {
	s := liveServer(t, "metrics", "web", nil, logRun{}, logRun{})
	wantAnswer(t, askQuestion(t, s, "anything weird with web latency"),
		"kwatch does not measure latency; it reads memory and CPU.")
}
