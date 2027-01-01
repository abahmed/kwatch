package detectors

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// eventRestartCase is a finding read from a Warning event. list lists
// its objects at listed and event notes the event, last seen at last;
// the finding is on id.
type eventRestartCase struct {
	name     string
	detector detection.Detector
	id       inventory.EntityID
	reason   string
	list     func(m *inventory.Model, listed time.Time)
	event    func(m *inventory.Model, last time.Time)
}

var (
	restartPod = inventory.CoreID(kube.KindPod, "default", "app")
	restartSet = inventory.EntityID{Kind: kube.KindStatefulSet,
		Group: "apps", Namespace: "default", Name: "db"}
	restartNode = inventory.CoreID(kube.KindNode, "", "node-a")
	restartCron = inventory.EntityID{Kind: kube.KindCronJob,
		Group: "batch", Namespace: "default", Name: "report"}
)

// listWith lists id with uid and attrs at listed.
func listWith(
	m *inventory.Model, id inventory.EntityID, uid string, listed time.Time,
	attrs map[string]inventory.Value,
) {
	m.Apply(inventory.Observation{Kind: inventory.Observed,
		Source: "test", At: listed, Entity: id, UID: uid,
		Attributes: attrs})
}

// restartNote notes a Warning event on about, five times, the last time
// at last.
func restartNote(
	m *inventory.Model, about inventory.EntityID, source, reason,
	message string, last time.Time,
) {
	m.Apply(inventory.Observation{Kind: inventory.Noted, Source: "test",
		At: last, Entity: about, Note: inventory.Note{At: last,
			Source: source, Reason: reason, Message: message, Count: 5,
			Warning: true}})
}

var pendingPod = map[string]inventory.Value{
	kube.AttrPhase: inventory.Text("Pending")}

func eventRestartCases() []eventRestartCase {
	return []eventRestartCase{
		{"volume event", Event{}, restartPod, "FailedMount",
			listPod(pendingPod),
			noteOn(restartPod, "kubelet", "FailedMount",
				`MountVolume.SetUp failed for volume "data"`)},
		{"unusual event", Event{}, restartPod,
			reasons.UnusualEvent("Frobnicated"), listPod(pendingPod),
			noteOn(restartPod, "frob", "Frobnicated", "frob failed")},
		{"node signal", NewNode(DefaultNotReady), restartNode,
			reasons.NodeConditionPrefix + "KernelOops",
			func(m *inventory.Model, listed time.Time) {
				listWith(m, restartNode, "node-uid", listed,
					conditionAttrs(nil, "Ready", "True", "KubeletReady",
						listed.Add(-48*time.Hour)))
			},
			noteOn(restartNode, "kernel-monitor", "KernelOops",
				"kernel: BUG: unable to handle page fault")},
		{"missed runs", Schedule{}, restartCron, reasons.CronJobMissedRuns,
			func(m *inventory.Model, listed time.Time) {
				listWith(m, restartCron, "cron-uid", listed, nil)
			},
			noteOn(restartCron, "cronjob-controller", "MissSchedule",
				"missed schedule to start a job")},
		{"probe", Container{}, probeRestartID, reasons.ReadinessProbeFailed,
			listProbing, noteOn(probeRestartID, "kubelet", "Unhealthy",
				"Readiness probe failed: HTTP probe failed with "+
					"statuscode: 503")},
		{"name taken", NewPod(PodThresholds{}), restartPod,
			reasons.PodNameTaken,
			func(m *inventory.Model, listed time.Time) {
				listPod(runningPod)(m, listed)
				listWith(m, restartSet, "set-uid", listed, nil)
			},
			noteOn(restartSet, "statefulset-controller",
				"ConflictingController",
				"pod default/app is not controlled by StatefulSet db")},
	}
}

var runningPod = map[string]inventory.Value{
	kube.AttrPhase: inventory.Text("Running")}

// listProbing lists restartPod running with its container not ready.
func listProbing(m *inventory.Model, listed time.Time) {
	listPod(runningPod)(m, listed)
	observeEntity(m, probeRestartID, listed, map[string]inventory.Value{
		kube.AttrState:     inventory.Text("running"),
		kube.AttrReady:     inventory.Bool(false),
		kube.AttrStartedAt: inventory.Time(podNodeNow.Add(-24 * time.Hour)),
	})
	relateEntity(m, probeRestartID, inventory.PartOf, restartPod)
}

// listPod lists restartPod with attrs.
func listPod(
	attrs map[string]inventory.Value,
) func(*inventory.Model, time.Time) {
	return func(m *inventory.Model, listed time.Time) {
		listWith(m, restartPod, "pod-uid", listed, attrs)
	}
}

// noteOn notes the event on about.
func noteOn(
	about inventory.EntityID, source, reason, message string,
) func(*inventory.Model, time.Time) {
	return func(m *inventory.Model, last time.Time) {
		restartNote(m, about, source, reason, message, last)
	}
}

// sinceOf is the start of the finding of reason among found.
func sinceOf(
	t *testing.T, found []detection.Finding, reason string,
) time.Time {
	t.Helper()
	for _, f := range found {
		if f.Reason == reason {
			return f.Since
		}
	}
	require.Failf(t, "finding missing", "no %s in %v", reason,
		findingReasons(found))
	return time.Time{}
}

// restartedModel is the model of a run that restored clocks before the
// sources listed again at listed.
func restartedModel(
	c eventRestartCase, clocks []inventory.EntityClock,
	listed, last time.Time,
) *inventory.Model {
	m := newTestModel()
	if clocks != nil {
		m.RestoreClocks(clocks, listed.Add(time.Minute))
	}
	c.list(m, listed)
	c.event(m, last)
	return m
}

// A failure read from a Warning event keeps its start across a restart.
// The restart lists the event again, and its note begins at the event's
// last sighting: read from the newest event, a failure that began
// minutes or hours ago would begin at the restart, and the failures
// that began with it would no longer count as having begun together.
func TestEventFindingsKeepTheirStartAcrossARestart(t *testing.T) {
	now := podNodeNow
	began, last := now.Add(-10*time.Minute), now.Add(-2*time.Minute)
	for _, c := range eventRestartCases() {
		t.Run(c.name, func(t *testing.T) {
			before := restartedModel(c, nil, began.Add(-time.Minute), began)
			r := detection.NewRegistry(nil, c.detector)
			found := r.Evaluate(before, began, c.id).Findings
			require.Equal(t, began, sinceOf(t, found, c.reason))

			onsets := r.ExportOnsets()
			clocks := before.ExportClocks(
				[]inventory.EntityID{c.id}, time.Time{})
			after := restartedModel(c, clocks, now, last)
			restarted := detection.NewRegistry(nil, c.detector)
			restarted.RestoreOnsets(onsets)
			found = restarted.Evaluate(after, now, c.id).Findings
			assert.Equal(t, began, sinceOf(t, found, c.reason),
				"the failure begins when it began, not at the restart")
		})
	}
}

// Without a saved start, as on a first run, each failure begins at the
// newest event that shows it.
func TestEventFindingsWithoutSavedStartBeginAtTheirEvent(t *testing.T) {
	now := podNodeNow
	last := now.Add(-2 * time.Minute)
	for _, c := range eventRestartCases() {
		t.Run(c.name, func(t *testing.T) {
			m := restartedModel(c, nil, now, last)
			r := detection.NewRegistry(nil, c.detector)
			found := r.Evaluate(m, now, c.id).Findings
			assert.Equal(t, last, sinceOf(t, found, c.reason))
		})
	}
}

// eventsSynced is a registry's sync state: every kind but the events
// is listed until listed is set.
type eventsSynced struct{ listed bool }

func (s *eventsSynced) synced(kind inventory.Kind) bool {
	return kind != kube.KindEvent || s.listed
}

// After a restart an object can be listed before its events are: the
// failure is not raised yet, and it must not lose the start it had
// before the restart.
func TestEventFindingsKeepTheirStartUntilTheEventsAreListed(t *testing.T) {
	now := podNodeNow
	began, last := now.Add(-10*time.Minute), now.Add(-2*time.Minute)
	for _, c := range eventRestartCases() {
		t.Run(c.name, func(t *testing.T) {
			before := restartedModel(c, nil, began.Add(-time.Minute), began)
			r := detection.NewRegistry(nil, c.detector)
			r.Evaluate(before, began, c.id)
			clocks := before.ExportClocks(
				[]inventory.EntityID{c.id}, time.Time{})

			after := newTestModel()
			after.RestoreClocks(clocks, now.Add(time.Minute))
			c.list(after, now)
			sync := &eventsSynced{}
			restarted := detection.NewRegistry(sync.synced,
				withEvents(c.detector)...)
			restarted.RestoreOnsets(r.ExportOnsets())
			restarted.Evaluate(after, now, c.id)

			c.event(after, last)
			sync.listed = true
			later := now.Add(time.Second)
			found := restarted.Evaluate(after, later, c.id).Findings
			assert.Equal(t, began, sinceOf(t, found, c.reason))
		})
	}
}

// withEvents is d with the Event detector, which reads every object's
// events.
func withEvents(d detection.Detector) []detection.Detector {
	if _, ok := d.(Event); ok {
		return []detection.Detector{d}
	}
	return []detection.Detector{Event{}, d}
}
