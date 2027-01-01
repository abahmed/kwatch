package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"strconv"

	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/dashboard"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/question"
)

// The question box is off unless the first variable names
// the model file.
const (
	questionModelEnv   = "KWATCH_QUESTION_MODEL"
	questionThreadsEnv = "KWATCH_QUESTION_THREADS"
)

// openQuestions loads the model once, at start, and hands it to the
// dashboard. A file that cannot be read leaves the box off.
func openQuestions(d *dashboard.Server) {
	path := os.Getenv(questionModelEnv)
	if d == nil || path == "" {
		return
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		klog.InfoS("this build has no question file, the question box stays off",
			"component", dashboardComponent)
		return
	}
	threads, err := strconv.Atoi(os.Getenv(questionThreadsEnv))
	if err != nil {
		threads = 1
	}
	reader, err := question.Open(path, threads)
	if err != nil {
		klog.ErrorS(err, "the question box stays off",
			"component", dashboardComponent)
		return
	}
	d.SetQuestions(reader)
}

// publishQuestionLogs lets the question box read a container's log when
// it is asked for, unless the configuration keeps kwatch from reading
// logs. withdraw ends it.
func (p *pipelineBuild) publishQuestionLogs() (withdraw func()) {
	dash := p.deps.dashboardServer
	if dash == nil || os.Getenv(questionModelEnv) == "" ||
		!p.deps.runtime.Application().InvestigationLogs {
		return func() {}
	}
	logs := kube.LogReader{Client: p.deps.clients.Kubernetes}
	dash.SetLiveLogs(func(ctx context.Context, id inventory.EntityID,
		previous bool,
	) ([]string, error) {
		if previous {
			return logs.PreviousLines(ctx, id)
		}
		return logs.CurrentRunLines(ctx, id)
	})
	return func() { dash.SetLiveLogs(nil) }
}
