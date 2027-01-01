package kube_test

import (
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func crashingNamedPod(uid string, created time.Time) *corev1.Pod {
	p := pod("db-0")
	p.UID = types.UID(uid)
	p.ResourceVersion = uid + "-1"
	p.CreationTimestamp = metav1.NewTime(created)
	p.Status.ContainerStatuses = []corev1.ContainerStatus{{
		Name: "app", Ready: false, RestartCount: 3,
		State: corev1.ContainerState{Waiting: &corev1.ContainerStateWaiting{
			Reason: "CrashLoopBackOff"}},
	}}
	return p
}

// savedClocks are the clocks of the pod db-0 and its container, through
// the JSON they are saved as.
func savedClocks(t *testing.T, m *inventory.Model) []inventory.EntityClock {
	t.Helper()
	ids := []inventory.EntityID{
		inventory.CoreID(kube.KindPod, testNamespace, "db-0"),
		kube.ContainerID(testNamespace, "db-0", "app"),
	}
	data, err := json.Marshal(m.ExportClocks(ids, time.Time{}))
	if err != nil {
		t.Fatal(err)
	}
	var saved []inventory.EntityClock
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	return saved
}

// restoredContainer restarts with saved, lists db-0 under uid and
// returns the first sighting and the state.reason Since of its
// container.
func restoredContainer(
	t *testing.T, saved []inventory.EntityClock, uid string,
	restart time.Time,
) (firstSeen, since time.Time) {
	t.Helper()
	tr := kube.NewTranslator(kube.PodSchema{})
	fresh := inventory.NewModel(inventory.Options{})
	fresh.RestoreClocks(saved, restart.Add(10*time.Minute))
	applyAll(t, fresh, tr.Added(
		crashingNamedPod(uid, restart.Add(-time.Minute)), true, restart))
	c, _ := fresh.Entity(kube.ContainerID(testNamespace, "db-0", "app"))
	reason, _ := c.Attribute(kube.AttrStateReason)
	return c.FirstSeen, reason.Since
}

// A container has no UID of its own. After a restart, the container of
// a pod created again under the same name (a StatefulSet pod) must not
// get the clocks of the old pod's container: it would read as failing
// for hours though its pod is a minute old. The container of the same
// pod keeps them.
func TestContainerClockFollowsItsPod(t *testing.T) {
	t0 := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	tr := kube.NewTranslator(kube.PodSchema{})
	old := inventory.NewModel(inventory.Options{})
	applyAll(t, old, tr.Added(crashingNamedPod("uid-old", t0), true, t0))
	saved := savedClocks(t, old)
	restart := t0.Add(3 * time.Hour)

	first, since := restoredContainer(t, saved, "uid-new", restart)
	if !first.Equal(restart) || !since.Equal(restart) {
		t.Errorf("container of the new pod: first seen %s, failing "+
			"since %s; want both at the restart %s", first, since, restart)
	}
	first, since = restoredContainer(t, saved, "uid-old", restart)
	if !first.Equal(t0) || !since.Equal(t0) {
		t.Errorf("container of the same pod: first seen %s, failing "+
			"since %s; want both at %s", first, since, t0)
	}
}

// A saved clock from a release without the parent's UID still loads and
// is put back.
func TestContainerClockWithoutParentStillRestores(t *testing.T) {
	t0 := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	tr := kube.NewTranslator(kube.PodSchema{})
	old := inventory.NewModel(inventory.Options{})
	applyAll(t, old, tr.Added(crashingNamedPod("uid-old", t0), true, t0))
	data, err := json.Marshal(old.ExportClocks([]inventory.EntityID{
		kube.ContainerID(testNamespace, "db-0", "app")}, time.Time{}))
	if err != nil {
		t.Fatal(err)
	}
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for _, c := range raw {
		delete(c, "Parent")
		delete(c, "ParentUID")
	}
	data, _ = json.Marshal(raw)
	var saved []inventory.EntityClock
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	first, _ := restoredContainer(t, saved, "uid-old", t0.Add(time.Hour))
	if !first.Equal(t0) {
		t.Errorf("first seen %s, want %s", first, t0)
	}
}
