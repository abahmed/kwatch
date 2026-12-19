package observe

import (
	"context"
	"errors"
	"time"
)

// ErrUnavailable: no backend of the kind was read, so there is nothing
// to ask. Callers treat it as "no evidence", not as a failure.
var ErrUnavailable = errors.New("no backend available")

// errorFilter keeps the lines that name a failure.
const errorFilter = ` |~ "(?i)(error|exception|fatal|panic|refused|` +
	`timeout|failed|denied|unauthorized|oom)"`

// LogRequest is one bounded read of a pod's logs.
type LogRequest struct {
	Namespace string
	Pod       string
	// Container is optional: empty reads every container of the pod.
	Container  string
	Start, End time.Time
	Limit      int
	// ErrorsOnly keeps the lines that name a failure.
	ErrorsOnly bool
}

// RangeQuery runs one range query on a metrics backend.
type RangeQuery func(
	ctx context.Context, query string, start, end time.Time,
	step time.Duration,
) ([]Series, error)

// LogQuery reads one bounded set of log lines from a log backend.
type LogQuery func(context.Context, LogRequest) ([]Line, error)

// QueryRange runs a range query on the metrics backend that was read.
func (d *Detector) QueryRange(
	ctx context.Context, query string, start, end time.Time,
	step time.Duration,
) ([]Series, error) {
	c := d.Metrics()
	if c == nil {
		return nil, ErrUnavailable
	}
	return c.QueryRange(ctx, query, start, end, step)
}

// ReadLogs reads a pod's lines from the log backend that was read,
// oldest first.
func (d *Detector) ReadLogs(
	ctx context.Context, r LogRequest,
) ([]Line, error) {
	c, scheme := d.Logs()
	if c == nil {
		return nil, ErrUnavailable
	}
	selector := scheme.Selector(r.Namespace, r.Pod, r.Container)
	if r.ErrorsOnly {
		selector += errorFilter
	}
	return c.QueryLines(ctx, selector, r.Start, r.End, r.Limit)
}
