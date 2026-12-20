package alertmanager

import (
	"sync"
	"time"

	"github.com/abahmed/kwatch/internal/audit"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// fakeModel holds entities and owner and selector relations.
type fakeModel struct {
	inventory.Reader
	exists map[inventory.EntityID]bool
	owners map[inventory.EntityID]inventory.EntityID
	attrs  map[inventory.EntityID]map[string]inventory.Value
}

func newFakeModel() *fakeModel {
	return &fakeModel{exists: map[inventory.EntityID]bool{},
		owners: map[inventory.EntityID]inventory.EntityID{},
		attrs:  map[inventory.EntityID]map[string]inventory.Value{}}
}

// Attribute reads an attribute of a present entity.
func (m *fakeModel) Attribute(
	id inventory.EntityID, name string,
) (inventory.Attribute, bool) {
	value, ok := m.attrs[id][name]
	return inventory.Attribute{Value: value}, ok
}

// EntitiesIn lists the present entities of one kind and namespace.
func (m *fakeModel) EntitiesIn(
	kind inventory.Kind, ns string,
) []inventory.EntityID {
	var out []inventory.EntityID
	for id := range m.exists {
		if id.Kind == kind && id.Namespace == ns {
			out = append(out, id)
		}
	}
	return out
}

// AttributeIn reads one attribute of the entities EntitiesIn lists.
func (m *fakeModel) AttributeIn(
	kind inventory.Kind, ns, name string,
) map[inventory.EntityID]inventory.Value {
	out := map[inventory.EntityID]inventory.Value{}
	for _, id := range m.EntitiesIn(kind, ns) {
		if value, ok := m.attrs[id][name]; ok {
			out[id] = value
		}
	}
	return out
}

// selects makes svc select pod by label, as a Service does: the selector
// is an attribute, never a stored relation.
func (m *fakeModel) selects(svc, pod inventory.EntityID) {
	for id, name := range map[inventory.EntityID]string{
		svc: kube.AttrSelector, pod: kube.AttrLabels} {
		if m.attrs[id] == nil {
			m.attrs[id] = map[string]inventory.Value{}
		}
		m.attrs[id][name] = inventory.Text("app=" + svc.Name)
	}
}

func (m *fakeModel) Exists(id inventory.EntityID) bool { return m.exists[id] }

func (m *fakeModel) Related(
	id inventory.EntityID, rel inventory.RelationType,
	_ inventory.Direction,
) []inventory.EntityID {
	switch rel {
	case inventory.OwnedBy:
		if o, ok := m.owners[id]; ok {
			return []inventory.EntityID{o}
		}
	}
	return nil
}

func (m *fakeModel) add(
	kind inventory.Kind, ns, name string,
) inventory.EntityID {
	id := inventory.CoreID(kind, ns, name)
	m.exists[id] = true
	return id
}

// shopModel has deployment api (replicaset api-1, pod api-1-a), a
// statefulset api of the same name, a node and a service.
func shopModel() *fakeModel {
	m := newFakeModel()
	dep := m.add(kube.KindDeployment, "shop", "api")
	rs := m.add(kube.KindReplicaSet, "shop", "api-1")
	pod := m.add(kube.KindPod, "shop", "api-1-a")
	m.owners[pod], m.owners[rs] = rs, dep
	m.add(kube.KindStatefulSet, "shop", "api")
	m.add(kube.KindNode, "", "node-1")
	svc := m.add(kube.KindService, "shop", "api")
	m.selects(svc, pod)
	m.add(kube.KindJob, "shop", "kube-state-metrics")
	return m
}

// recordSink keeps the batches it gets and accepts up to limit events
// (all when limit is negative).
type recordSink struct {
	mu      sync.Mutex
	batches []Batch
	limit   int
}

func (s *recordSink) Submit(b Batch) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.batches = append(s.batches, b)
	if s.limit >= 0 && len(b.Events) > s.limit {
		return s.limit
	}
	return len(b.Events)
}

func (s *recordSink) events() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Event
	for _, b := range s.batches {
		out = append(out, b.Events...)
	}
	return out
}

var testStart = time.Date(2026, 9, 29, 3, 0, 0, 0, time.UTC)

// testClock is a controllable clock.
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

type rig struct {
	proc  *Processor
	sink  *recordSink
	track *Tracker
	clock *testClock
	lines []audit.AlertLine
}

func newRig(opts Options) *rig {
	r := &rig{sink: &recordSink{limit: -1}, clock: &testClock{t: testStart}}
	r.track = NewTracker(r.clock.Now)
	r.proc = NewProcessor(opts, NewResolver(shopModel()), r.sink, r.track,
		func(l audit.AlertLine) { r.lines = append(r.lines, l) },
		r.clock.Now)
	return r
}

func firing(labels map[string]string) Alert {
	return Alert{Status: StatusFiring, Labels: labels,
		StartsAt: testStart, Fingerprint: labels["alertname"] + "-fp"}
}

func group(alerts ...Alert) Payload {
	return Payload{Version: "4", GroupKey: "g1", Alerts: alerts}
}
