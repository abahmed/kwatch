package investigate

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/observe"
)

var (
	shopPod = inventory.CoreID(kube.KindPod, "shop", "api-1")
	shopCtr = kube.ContainerID("shop", "api-1", "app")
)

// series is a run of one point a minute ending at investigatedAt.
func series(container string, values ...float64) observe.Series {
	s := observe.Series{Labels: map[string]string{"container": container}}
	start := investigatedAt.Add(-time.Duration(len(values)) * time.Minute)
	for i, v := range values {
		s.Points = append(s.Points, observe.Point{
			At: start.Add(time.Duration(i) * time.Minute), Value: v})
	}
	return s
}

func mib(n float64) float64 { return n * (1 << 20) }

// queries records what was asked and answers every query alike.
// queries is a fake metrics backend. The checks of one investigation
// run at once, so it records what they ask under a lock.
type queries struct {
	mu    sync.Mutex
	asked []string
	reply []observe.Series
	err   error
}

func (q *queries) run(
	_ context.Context, query string, _, _ time.Time, _ time.Duration,
) ([]observe.Series, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.asked = append(q.asked, query)
	return q.reply, q.err
}

func oomIncident() incident.Incident {
	return incidentOf(shopCtr, finding(shopCtr, "OOMKilled"))
}

func TestMetricsMemoryWordsTheHourAsFacts(t *testing.T) {
	q := &queries{reply: []observe.Series{
		series("app", mib(100), mib(150), mib(200), mib(260), mib(320),
			mib(380), mib(440), mib(500))}}
	s := Sources{Model: testModel(t), Metrics: q.run}

	_, r := planAndRun(t, s, oomIncident())

	secs := sectionsOf(r, incident.CheckMetricsMemory)
	require.Len(t, secs, 1)
	assert.Equal(t, "api-1", secs[0].Subject)
	require.NotEmpty(t, secs[0].Facts)
	f := secs[0].Facts[0]
	assert.Equal(t, "app: working set", f.Label)
	assert.Contains(t, f.Value, "from 100 MiB")
	assert.Contains(t, f.Value, "peak 500 MiB")
	assert.Contains(t, f.Value, "rose through most of the window")
	var asked string
	for _, a := range q.asked {
		if strings.Contains(a, "container_memory_working_set_bytes") {
			asked = a
		}
	}
	assert.Contains(t, asked, `pod="api-1"`)
	assert.Contains(t, asked, `namespace="shop"`)
	assert.Contains(t, asked, `container!="POD"`)
}

func TestMetricsAddNothingWithoutData(t *testing.T) {
	tests := []struct {
		name string
		q    *queries
		off  bool
	}{
		{"no series", &queries{}, false},
		{"query fails", &queries{err: errors.New("boom")}, false},
		{"one point", &queries{reply: []observe.Series{
			series("app", 1)}}, false},
		{"source off", &queries{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := Sources{Model: testModel(t), Metrics: tt.q.run}
			if tt.off {
				s.Metrics = nil
			}
			_, r := planAndRun(t, s, oomIncident())
			for _, c := range []string{incident.CheckMetricsMemory,
				incident.CheckMetricsThrottle} {
				assert.Empty(t, sectionsOf(r, c), c)
			}
		})
	}
}

func TestMetricsThrottleNeedsRealThrottling(t *testing.T) {
	tests := []struct {
		name string
		peak float64
		want bool
	}{
		{"barely throttled", 0.02, false},
		{"throttled", 0.6, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := &queries{reply: []observe.Series{
				series("app", 0, tt.peak, tt.peak/2)}}
			s := Sources{Model: testModel(t), Metrics: q.run}
			p := incidentOf(shopCtr, finding(shopCtr, "CrashLoop"))

			_, r := planAndRun(t, s, p)

			secs := sectionsOf(r, incident.CheckMetricsThrottle)
			assert.Equal(t, tt.want, len(secs) == 1)
			if tt.want {
				assert.Contains(t, secs[0].Facts[0].Value, "peak 60%")
			}
		})
	}
}

func TestBackendLogsCoverAPodThatIsGone(t *testing.T) {
	var asked []observe.LogRequest
	logs := func(_ context.Context, r observe.LogRequest) (
		[]observe.Line, error) {
		asked = append(asked, r)
		return []observe.Line{
			{Text: "starting"},
			{Text: "db password=hunter2hunter2hunter2 failed: " +
				"connection refused"}}, nil
	}
	s := Sources{Model: testModel(t), BackendLogs: logs,
		Tail: goneTail()}

	_, r := planAndRun(t, s, oomIncident())

	secs := sectionsOf(r, incident.CheckBackendLogs)
	require.Len(t, secs, 1)
	assert.Equal(t, "api-1", secs[0].Subject)
	require.Len(t, secs[0].Lines, 2)
	assert.NotContains(t, strings.Join(secs[0].Lines, "\n"), "hunter2")
	assert.Equal(t, []int{1}, secs[0].Matched)
	require.Len(t, asked, 1)
	assert.Equal(t, "app", asked[0].Container)
	assert.Equal(t, investigatedAt.Add(logWindowAfter), asked[0].End)
}

func TestBackendLogsSkipAPodKwatchCanRead(t *testing.T) {
	asked := 0
	logs := func(context.Context, observe.LogRequest) (
		[]observe.Line, error) {
		asked++
		return []observe.Line{{Text: "x"}}, nil
	}
	model := testModel(t, observed(shopPod, nil))
	tests := []struct {
		name string
		tail LogTail
		kept bool
		want int
	}{
		{"live read works", goneTail(), false, 0},
		{"live reads unavailable", nil, false, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked = 0
			s := Sources{Model: model, BackendLogs: logs, Tail: tt.tail}
			planAndRun(t, s, oomIncident())
			assert.Equal(t, tt.want, asked)
		})
	}
}

func TestBackendLogsStayOffWhenLogsAreOff(t *testing.T) {
	logs := func(context.Context, observe.LogRequest) (
		[]observe.Line, error) {
		t.Fatal("log backend read while logs are off")
		return nil, nil
	}
	s := Sources{Model: testModel(t), BackendLogs: logs, LogsOff: true}
	_, r := planAndRun(t, s, oomIncident())
	assert.Empty(t, sectionsOf(r, incident.CheckBackendLogs))
}

func TestBackendLogsReadTheNamedRootWorkloadForFailures(t *testing.T) {
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "db")
	dbPod := inventory.CoreID(kube.KindPod, "shop", "db-0")
	model := testModel(t, observed(deploy, nil), observed(dbPod, nil),
		related(dbPod, inventory.OwnedBy, deploy))
	var asked []observe.LogRequest
	logs := func(_ context.Context, r observe.LogRequest) (
		[]observe.Line, error) {
		asked = append(asked, r)
		return []observe.Line{{Text: "FATAL: out of connections"}}, nil
	}
	s := Sources{Model: model, BackendLogs: logs, Tail: goneTail(),
		Kept: nil}
	p := incidentOf(deploy, finding(shopCtr, "CrashLoop"))

	_, r := planAndRun(t, s, p)

	var dep []observe.LogRequest
	for _, a := range asked {
		if a.Pod == "db-0" {
			dep = append(dep, a)
		}
	}
	require.Len(t, dep, 1)
	assert.True(t, dep[0].ErrorsOnly)
	assert.LessOrEqual(t, dep[0].Limit, dependencyLogLines)
	found := false
	for _, sec := range sectionsOf(r, incident.CheckBackendLogs) {
		found = found || strings.Contains(sec.Subject, "db-0")
	}
	assert.True(t, found)
}

// The section is redacted before anything bounds the report.
func TestLogSectionRedactsAndCapsLikeAContainerLog(t *testing.T) {
	var lines []observe.Line
	for i := 0; i < 300; i++ {
		lines = append(lines, observe.Line{Text: "line"})
	}
	lines = append(lines, observe.Line{
		Text: "password=hunter2hunter2hunter2 refused"})

	sec, ok := logSection(logTarget{ref: podRef{"shop", "api-1"}}, lines,
		investigatedAt)

	require.True(t, ok)
	assert.LessOrEqual(t, len(sec.Lines), 200)
	assert.NotContains(t, strings.Join(sec.Lines, "\n"), "hunter2")
	_, ok = logSection(logTarget{}, nil, investigatedAt)
	assert.False(t, ok, "no lines, no section")
}
