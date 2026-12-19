package pipeline

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

var (
	editStart  = time.Date(2026, 9, 29, 10, 10, 4, 0, time.UTC)
	editTime   = time.Date(2026, 9, 29, 10, 10, 0, 0, time.UTC)
	editSecret = inventory.CoreID(kube.KindSecret, "ns", "s")
)

// editModel holds a Secret written at editTime and one pod that reads
// it per entry of starts, each owned by the named ReplicaSet.
func editModel(
	t *testing.T, edited time.Time, pods map[string]time.Time,
) *inventory.Model {
	t.Helper()
	m := inventory.NewModel(inventory.Options{})
	apply := func(o inventory.Observation) {
		if _, err := m.Apply(o); err != nil {
			t.Fatal(err)
		}
	}
	attrs := map[string]inventory.Value{
		kube.AttrDataDigest: inventory.Text("d1")}
	if !edited.IsZero() {
		attrs[kube.AttrDataEdited] = inventory.Time(edited)
	}
	apply(inventory.Observation{Kind: inventory.Observed,
		Source: "kubernetes", At: editStart, Entity: editSecret,
		Attributes: attrs})
	for name, started := range pods {
		pod := inventory.CoreID(kube.KindPod, "ns", name[:1])
		apply(inventory.Observation{Kind: inventory.Observed,
			Source: "kubernetes", At: editStart, Entity: pod,
			Attributes: map[string]inventory.Value{
				kube.AttrContainersStarted: inventory.Time(started)}})
		apply(inventory.Observation{Kind: inventory.Related,
			Source: "kubernetes", At: editStart, Entity: pod,
			Relation: inventory.References,
			Targets:  []inventory.EntityID{editSecret}})
		rs := inventory.CoreID(kube.KindReplicaSet, "ns", name[2:])
		apply(inventory.Observation{Kind: inventory.Related,
			Source: "kubernetes", At: editStart, Entity: pod,
			Relation: inventory.OwnedBy,
			Targets:  []inventory.EntityID{rs}})
	}
	return m
}

func TestEditedBeforeStartTellsAnEditTheReadersLivedThrough(t *testing.T) {
	old := editTime.Add(-time.Hour)
	m := editModel(t, editTime, map[string]time.Time{"a-rs1": old})
	got := EditedBeforeStart(m, nil, nil, editStart)
	if len(got) != 1 || got[0].Entity != editSecret {
		t.Fatalf("changes = %v, want one for the Secret", got)
	}
	c := got[0].Change
	if !c.At.Equal(editTime) || !c.Observed.Equal(editStart) ||
		c.Actor != EditedBeforeStartActor || c.Revision != "d1" {
		t.Errorf("change = %+v", c)
	}
}

func TestEditedBeforeStartInventsNothing(t *testing.T) {
	old := editTime.Add(-time.Hour)
	young := editTime.Add(time.Minute)
	cases := map[string]*inventory.Model{
		"edit time unknown": editModel(t, time.Time{},
			map[string]time.Time{"a-rs1": old}),
		"readers started after": editModel(t, editTime,
			map[string]time.Time{"a-rs1": young}),
		"a rollout followed": editModel(t, editTime,
			map[string]time.Time{"a-rs1": old, "b-rs2": young}),
		"no known reader": editModel(t, editTime, nil),
	}
	for name, m := range cases {
		if got := EditedBeforeStart(m, nil, nil, editStart); len(got) != 0 {
			t.Errorf("%s: invented %v", name, got)
		}
	}
}

func TestEditedBeforeStartKeepsAScaleUp(t *testing.T) {
	old := editTime.Add(-time.Hour)
	m := editModel(t, editTime, map[string]time.Time{
		"a-rs1": old, "b-rs1": editTime.Add(time.Minute)})
	if got := EditedBeforeStart(m, nil, nil, editStart); len(got) != 1 {
		t.Errorf("a scale-up hid the edit: %v", got)
	}
}

func TestEditedBeforeStartSkipsWhatIsAlreadyChanged(t *testing.T) {
	old := editTime.Add(-time.Hour)
	m := editModel(t, editTime, map[string]time.Time{"a-rs1": old})
	known := []inventory.Observation{{Entity: editSecret}}
	if got := EditedBeforeStart(m, known, nil, editStart); len(got) != 0 {
		t.Errorf("a downtime change was doubled: %v", got)
	}
	if _, err := m.Apply(inventory.Observation{Kind: inventory.Changed,
		Source: "kubernetes", At: editTime, Entity: editSecret,
		Change: inventory.Change{At: editTime}}); err != nil {
		t.Fatal(err)
	}
	if got := EditedBeforeStart(m, nil, nil, editStart); len(got) != 0 {
		t.Errorf("a recorded change was doubled: %v", got)
	}
	unsynced := func(inventory.Kind) bool { return false }
	m2 := editModel(t, editTime, map[string]time.Time{"a-rs1": old})
	if got := EditedBeforeStart(m2, nil, unsynced, editStart); len(got) != 0 {
		t.Errorf("a kind not fully listed was judged: %v", got)
	}
}
