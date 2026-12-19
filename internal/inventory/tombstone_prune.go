package inventory

import (
	"sort"
	"time"
)

// MaxPodTombstones bounds the tombstones of removed pods and
// containers. A replaced pod leaves two of about 1.3 KB each, so on a
// cluster that replaces thousands of pods an hour an age bound alone
// lets them grow with the churn. The count is above what the two hours
// they are kept hold at 6,000 replacements an hour (24,000), so the age
// decides in normal use and the cap only holds back a flood; the
// oldest go first, at the next prune. About 40 MB at most.
const MaxPodTombstones = 30000

// Pods and containers are spelled here, as nodeKind is: the kube
// package that names them imports this one.
const (
	podKind       Kind = "pod"
	containerKind Kind = "container"
)

// MaxChurnTombstones bounds the tombstones of custom resources of a
// churning kind (see churning). A busy operator makes thousands of
// short-lived objects an hour; the notes window keeps about a third of
// this at 3,000 an hour, so the age decides in normal use. Oldest go
// first. About 25 MB at most.
const MaxChurnTombstones = 20000

// ChurnThreshold is how many objects of one custom kind may be deleted
// within the notes window before the kind counts as churning: the
// objects an operator makes and discards in bulk (certificate requests,
// node claims, backup runs), as opposed to the few that configure it.
// An authored kind (a controller, a policy, a config) is deleted a few
// times a day, far under it.
const ChurnThreshold = 100

// kindKey names a custom kind: its API group and kind.
type kindKey struct {
	group string
	kind  Kind
}

// churnSet holds the custom kinds that churn at this prune pass.
type churnSet map[kindKey]bool

// shortLived reports a record of a pod or container. They are the
// churn: workloads, nodes and controllers are few, and what explains an
// incident (a removed node, a deleted Deployment) outlives them, so
// those keep the full ChangeRetention.
func (r *record) shortLived() bool {
	id := r.entity.ID
	return id.Group == "" && (id.Kind == podKind || id.Kind == containerKind)
}

// custom reports a record of a custom resource.
func (r *record) custom() bool { return r.entity.ID.Group != "" }

func (r *record) kindKey() kindKey {
	return kindKey{group: r.entity.ID.Group, kind: r.entity.ID.Kind}
}

// goneTime is when a tombstone's entity was deleted: the time of the
// deletion, or of its last change when a restart restored it without
// one (RestoreHistory does not set goneAt).
func (r *record) goneTime() time.Time {
	if !r.goneAt.IsZero() {
		return r.goneAt
	}
	var last time.Time
	for _, change := range r.changes {
		if change.At.After(last) {
			last = change.At
		}
	}
	return last
}

// HoldTombstones names the entities whose tombstones must outlive the
// short retention of pods and containers: the objects of the open
// incidents. It replaces the earlier set, so the owner calls it with
// all of them before each prune.
func (m *Model) HoldTombstones(ids []EntityID) {
	held := make(map[EntityID]bool, len(ids))
	for _, id := range ids {
		held[id] = true
	}
	m.mu.Lock()
	m.held = held
	m.mu.Unlock()
}

// expendable reports a tombstone that nothing holds and that is
// short-lived: a pod or container, or a custom resource of a churning
// kind. No pinned history (an open incident restored it) and not named
// by HoldTombstones. The caller holds the lock.
func (m *Model) expendable(rec *record, churn churnSet) bool {
	if rec.present || rec.pinned || m.held[rec.entity.ID] {
		return false
	}
	return rec.shortLived() || rec.custom() && churn[rec.kindKey()]
}

// churning finds the custom kinds with more than ChurnThreshold
// tombstones deleted since before. It is read from the tombstones, so
// it needs no state of its own and holds after a restart; a kind that
// churns is still seen to once the older ones are gone, as long as the
// rate lasts. The caller holds the lock.
func (m *Model) churning(before time.Time) churnSet {
	counts := map[kindKey]int{}
	for _, rec := range m.records {
		if rec.present || !rec.custom() || rec.goneTime().Before(before) {
			continue
		}
		counts[rec.kindKey()]++
	}
	churn := churnSet{}
	for key, n := range counts {
		if n > ChurnThreshold {
			churn[key] = true
		}
	}
	return churn
}

// goneRef is an expendable tombstone that survived the age bound.
type goneRef struct {
	id EntityID
	at time.Time
}

// pruneScope is what one prune pass knows across its chunks: the age
// of the notes, the churning kinds, and the tombstones kept so far,
// listed for the count caps (pods and containers, custom resources).
type pruneScope struct {
	before time.Time
	churn  churnSet
	pods   []goneRef
	custom []goneRef
}

// dropShortLived deletes an expendable tombstone older than the scope's
// before and reports it. The rules that read a deleted pod (the node it
// ran on, the pods a removed node took down, a root deleted while
// failing) look back the causal window of the application, half an
// hour, plus slack; before is the age of the notes, 2 h in the
// application. Older history is in the persistent store, and pods are
// not in it. A younger one is listed for its count cap. The caller
// holds the lock.
func (m *Model) dropShortLived(rec *record, sc *pruneScope) bool {
	if !m.expendable(rec, sc.churn) {
		return false
	}
	at := rec.goneTime()
	if !at.Before(sc.before) {
		ref := goneRef{id: rec.entity.ID, at: at}
		if rec.custom() {
			sc.custom = append(sc.custom, ref)
		} else {
			sc.pods = append(sc.pods, ref)
		}
		return false
	}
	delete(m.records, rec.entity.ID)
	return true
}

// capTombstones drops the oldest of gone beyond limit. A record that
// came back or was held since is left.
func (m *Model) capTombstones(
	gone []goneRef, limit int, churn churnSet,
) {
	excess := len(gone) - limit
	if excess <= 0 {
		return
	}
	sort.Slice(gone, func(i, j int) bool {
		if !gone[i].at.Equal(gone[j].at) {
			return gone[i].at.Before(gone[j].at)
		}
		return gone[i].id.String() < gone[j].id.String()
	})
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, ref := range gone[:excess] {
		if rec := m.records[ref.id]; rec != nil && m.expendable(rec, churn) {
			delete(m.records, ref.id)
		}
	}
}
