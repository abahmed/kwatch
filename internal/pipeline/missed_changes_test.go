package pipeline

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// missedFixture is a model of what a cluster lists at editStart.
type missedFixture struct {
	t *testing.T
	m *inventory.Model
}

func newMissedFixture(t *testing.T) missedFixture {
	return missedFixture{t, inventory.NewModel(inventory.Options{})}
}

func (f missedFixture) apply(o inventory.Observation) {
	f.t.Helper()
	o.Source = "kubernetes"
	if o.At.IsZero() {
		o.At = editStart
	}
	_, err := f.m.Apply(o)
	assert.NoError(f.t, err)
}

func (f missedFixture) add(
	kind inventory.Kind, name string, attrs map[string]inventory.Value,
) inventory.EntityID {
	id := inventory.CoreID(kind, "ns", name)
	if kind == kube.KindNamespace {
		id = inventory.CoreID(kind, "", name)
	}
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: id,
		Attributes: attrs})
	return id
}

func (f missedFixture) set(
	owner inventory.EntityID, name, revision, image string, at time.Time,
) {
	id := f.add(kube.KindReplicaSet, name, map[string]inventory.Value{
		kube.AttrRevision:       inventory.Text(revision),
		kube.AttrTemplateImages: inventory.Text(image),
		kube.AttrCreated:        inventory.Time(at)})
	f.apply(inventory.Observation{Kind: inventory.Related, Entity: id,
		Relation: inventory.OwnedBy, Targets: []inventory.EntityID{owner}})
}

func (f missedFixture) read(diff ReleaseDiff) []inventory.Observation {
	return EditedBeforeStart(f.m, nil, nil, diff, editStart)
}

func ago(d time.Duration) time.Time { return editStart.Add(-d) }

func TestAReleaseBeforeStartIsReadFromItsReplicaSets(t *testing.T) {
	f := newMissedFixture(t)
	api := f.add(kube.KindDeployment, "api", nil)
	f.set(api, "api-1", "1", "api:1", ago(48*time.Hour))
	f.set(api, "api-2", "2", "api:2", ago(10*time.Minute))
	got := f.read(nil)
	assert.Len(t, got, 1)
	assert.Equal(t, api, got[0].Entity)
	assert.True(t, got[0].Change.At.Equal(ago(10*time.Minute)))
	assert.Equal(t, []inventory.FieldChange{{Path: "containers[].image",
		Before: "api:1", After: "api:2"}}, got[0].Change.Fields)

	exact := []inventory.FieldChange{{Path: "containers[app].env.DB"}}
	got = f.read(func(_, _ inventory.EntityID) (
		[]inventory.FieldChange, bool) {
		return exact, true
	})
	assert.Equal(t, exact, got[0].Change.Fields)
}

func TestARollbackBeforeStartIsNotDatedByItsOldReplicaSet(t *testing.T) {
	f := newMissedFixture(t)
	api := f.add(kube.KindDeployment, "api", nil)
	f.set(api, "api-1", "3", "api:1", ago(48*time.Hour))
	f.set(api, "api-2", "2", "api:2", ago(10*time.Minute))
	assert.Empty(t, f.read(nil))
}

func TestAFirstReleaseIsNoChange(t *testing.T) {
	f := newMissedFixture(t)
	api := f.add(kube.KindDeployment, "api", nil)
	f.set(api, "api-1", "1", "api:1", ago(10*time.Minute))
	assert.Empty(t, f.read(nil))
}

func TestAStatefulSetReleaseBeforeStartIsReadFromItsRevisions(
	t *testing.T,
) {
	f := newMissedFixture(t)
	db := f.add(kube.KindStatefulSet, "db", nil)
	for name, at := range map[string]time.Time{
		"1": ago(48 * time.Hour), "2": ago(10 * time.Minute)} {
		id := f.add(kube.KindControllerRevision, "db-"+name,
			map[string]inventory.Value{
				kube.AttrRevision: inventory.Text(name),
				kube.AttrCreated:  inventory.Time(at)})
		f.apply(inventory.Observation{Kind: inventory.Related,
			Entity: id, Relation: inventory.OwnedBy,
			Targets: []inventory.EntityID{db}})
	}
	got := f.read(nil)
	assert.Len(t, got, 1)
	assert.Equal(t, db, got[0].Entity)
	assert.Equal(t, []inventory.FieldChange{{Path: "spec.template",
		Before: "db-1", After: "db-2"}}, got[0].Change.Fields)
}

func TestAPolicyAddedToAnOldNamespaceIsAChange(t *testing.T) {
	for age, want := range map[time.Duration]int{
		48 * time.Hour: 1, 12 * time.Minute: 0} {
		f := newMissedFixture(t)
		f.add(kube.KindNamespace, "ns", map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(ago(age))})
		f.add(kube.KindNetworkPolicy, "deny", map[string]inventory.Value{
			kube.AttrCreated: inventory.Time(ago(10 * time.Minute))})
		assert.Len(t, f.read(nil), want, "namespace made %s ago", age)
	}
}

func TestAScaleToZeroBeforeStartIsDated(t *testing.T) {
	f := newMissedFixture(t)
	f.add(kube.KindDeployment, "db", map[string]inventory.Value{
		kube.AttrCreated:     inventory.Time(ago(48 * time.Hour)),
		kube.AttrSpecWritten: inventory.Time(ago(10 * time.Minute))})
	got := f.read(nil)
	assert.Len(t, got, 1)
	assert.Equal(t, inventory.ClassScale, got[0].Change.Classify())
}

// A workload kwatch saw at zero before it was written to again was not
// scaled down by that write, though kwatch restarted since.
func TestAWriteToAWorkloadSeenAtZeroIsNoScaleDown(t *testing.T) {
	f := newMissedFixture(t)
	db := inventory.CoreID(kube.KindDeployment, "ns", "db")
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: db,
		At: ago(time.Hour), Attributes: map[string]inventory.Value{
			kube.AttrReplicas: inventory.Number(0),
			kube.AttrCreated:  inventory.Time(ago(48 * time.Hour))}})
	f.apply(inventory.Observation{Kind: inventory.Observed, Entity: db,
		Attributes: map[string]inventory.Value{
			kube.AttrReplicas:    inventory.Number(0),
			kube.AttrCreated:     inventory.Time(ago(48 * time.Hour)),
			kube.AttrSpecWritten: inventory.Time(ago(10 * time.Minute))}})
	assert.Empty(t, f.read(nil))
}

func TestMissedKindsWaitForWhatTheyNeed(t *testing.T) {
	due, waiting := splitListed(missedKinds,
		func(k inventory.Kind) bool { return k != kube.KindReplicaSet })
	for _, k := range due {
		assert.NotEqual(t, kube.KindDeployment, k.kind)
	}
	assert.Len(t, waiting, 3)
}

// A release that followed a stored Helm revision is that release's work;
// one made long after it is not.
func TestAMissedReleaseNamesTheHelmReleaseThatMadeIt(t *testing.T) {
	for stored, want := range map[time.Duration]string{
		11 * time.Minute: "helm/ns/shop", 3 * time.Hour: ""} {
		f := newMissedFixture(t)
		api := f.add(kube.KindDeployment, "api", nil)
		f.set(api, "api-1", "1", "api:1", ago(48*time.Hour))
		f.set(api, "api-2", "2", "api:2", ago(10*time.Minute))
		release := f.add(kube.KindHelmRelease, "shop",
			map[string]inventory.Value{kube.AttrHelmRevisionCreated: inventory.
				Time(ago(stored))})
		f.apply(inventory.Observation{Kind: inventory.Related, Entity: api,
			Relation: inventory.DeployedBy,
			Targets:  []inventory.EntityID{release}})

		got := f.read(nil)
		assert.Len(t, got, 1)
		assert.Equal(t, want, got[0].Change.App)
	}
}

// A Service added to a namespace that was there before it is a change.
func TestAServiceAddedLateIsAChange(t *testing.T) {
	f := newMissedFixture(t)
	f.add(kube.KindNamespace, "ns", map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(ago(48 * time.Hour))})
	id := f.add(kube.KindService, "api", map[string]inventory.Value{
		kube.AttrCreated: inventory.Time(ago(10 * time.Minute))})

	got := f.read(nil)
	assert.Len(t, got, 1)
	assert.Equal(t, id, got[0].Entity)
	assert.True(t, got[0].Change.Created)
}
