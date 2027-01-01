package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// runRead is one ended run as kwatch read it: its first and highest use
// of the 64Mi limit, how long it lasted, and how long before the last
// run's start it ended.
type runRead struct {
	first, peak float64
	lasted      time.Duration
	before      time.Duration
}

// quickKillAfter OOM-kills both replicas of api 40 seconds after a start,
// with prev as the previous run of the memory history and earlier, when
// not nil, the run before it.
func quickKillAfter(
	f *fixture, prev runRead, earlier *runRead,
) inventory.EntityID {
	pods := f.workload("shop", "api", 2)
	started := t0.Add(time.Hour)
	for _, pod := range pods {
		attrs := map[string]inventory.Value{
			kube.AttrMemoryLimit: inventory.Number(64 << 20),
			kube.AttrLastStarted: inventory.Time(started),
			kube.AttrLastFinished: inventory.Time(
				started.Add(40 * time.Second)),
		}
		runAttrs(attrs, runHistories[0], prev, started)
		if earlier != nil {
			runAttrs(attrs, runHistories[1], *earlier, started)
		}
		f.observe(containerOf(pod), attrs)
		f.fail(containerOf(pod), "OOMKilled", failingH, 2, "")
	}
	return containerOf(pods[0])
}

func runAttrs(
	attrs map[string]inventory.Value, names [4]string, r runRead,
	started time.Time,
) {
	attrs[names[0]] = inventory.Number(r.first)
	attrs[names[1]] = inventory.Number(r.peak)
	attrs[names[2]] = inventory.Time(started.Add(-r.before))
	attrs[names[3]] = inventory.Number(r.lasted.Seconds())
}

// TestMemoryLimitNeedsMoreThanOneQuickKillAfterALongRun: a quick kill
// blames the limit unless kwatch read a long run just before it that
// stayed clear of the limit. The killed run itself, read as the
// previous run, says nothing about the run before; the earlier run does.
func TestMemoryLimitNeedsMoreThanOneQuickKillAfterALongRun(t *testing.T) {
	long := runRead{30 << 20, 40 << 20, 11 * time.Hour, time.Minute}
	quick := runRead{40 << 20, 60 << 20, 30 * time.Second, time.Minute}
	killed := runRead{40 << 20, 60 << 20, 30 * time.Second,
		-30 * time.Second}
	atLimit := runRead{50 << 20, 62 << 20, 4 * time.Hour, time.Minute}
	cases := []struct {
		name    string
		prev    runRead
		earlier *runRead
		blamed  bool
	}{
		{"long run below the limit before", long, nil, false},
		{"killed run read, long run before it", killed, &long, false},
		{"short run before", quick, nil, true},
		{"killed run read, short run before it", killed, &quick, true},
		{"long run at the limit before", atLimit, nil, true},
		{"long run ended long before", runRead{30 << 20, 40 << 20,
			11 * time.Hour, time.Hour}, nil, true},
		{"only the killed run read", killed, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			effect := quickKillAfter(f, tc.prev, tc.earlier)
			c, ok := f.explain().CauseOf(effect)
			if blamed := ok && c.Row == memoryLimitRow; blamed != tc.blamed {
				t.Fatalf("limit blamed = %v, want %v (cause %+v)",
					blamed, tc.blamed, c)
			}
		})
	}
}
