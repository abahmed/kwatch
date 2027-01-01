package pipeline

import (
	"sort"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/storage"
)

// Persisted change history. The timeline keeps a one-line text per
// change; this keeps the whole inventory.Change (fields, actor, revision,
// times) so a restart can put it back into the change ring. Records
// are versioned, so a later format can be told from this one.
const (
	// changeStream is the single log stream of the changes bucket. One
	// stream keeps every record in time order, so a restart reads the
	// last day with one range scan.
	changeStream = "cluster"
	// recordVersion is the format of changeRecord and healthyRecord.
	recordVersion = 1
	// maxRestoredChanges bounds how many records a restart restores,
	// the newest kept: enough for the day it restores on a cluster of
	// 15,000 pods (about 75,000 records, most of them deleted
	// short-lived custom resources). The change ring keeps its own
	// bound; the rest goes to the histories of the objects. Restoring
	// that day takes about 40 MiB until the model's first prune drops
	// the tombstones of churning kinds (inventory.MaxChurnTombstones).
	maxRestoredChanges = 100000
	// maxPendingChanges bounds changes waiting for the writer. When the
	// store is slow, the oldest are dropped first.
	maxPendingChanges = 2048
	// maxRestoredHealthy bounds how many last-healthy records a restart
	// restores: those of the open incidents' workloads first, then the
	// newest (boundHealthy). A record is about 200 bytes and lapses 30
	// days after its newest served revision at the latest, so the bound
	// holds every workload of a large cluster.
	maxRestoredHealthy = 50000
	// healthyRetention is how long a last-healthy record stays on disk.
	healthyRetention = 7 * 24 * time.Hour
	// healthyKeyPrefix keys the last-healthy records in the state bucket.
	healthyKeyPrefix = "pipeline.healthy/"
)

// changeRecord is one persisted change.
type changeRecord struct {
	V         int
	Change    inventory.Change
	ChangeSet string `json:",omitempty"`
	// Gone are the attributes handed over with a deletion, such as who
	// a deleted binding bound (inventory.Model.GoneAttribute). Older
	// records have none.
	Gone map[string]inventory.Value `json:",omitempty"`
}

// healthyRecord is the last time a workload was healthy, and the
// revisions kwatch saw it serve (served.go). Served is optional, so a
// record saved before it loads with none; it holds at most
// inventory.MaxServedRevisions entries.
type healthyRecord struct {
	V      int
	Mark   inventory.HealthMark
	Served []inventory.ServedRevision `json:",omitempty"`
	// forget asks a save to drop the stored Served, and replace to
	// write Served over the stored list rather than merge it in
	// (mergeServed). Neither is persisted.
	forget  bool
	replace bool
}

// changeStore is the part of a store that persists changes. It is
// optional so test stores need not implement it.
type changeStore interface {
	AppendChanges([]changeRecord) error
	// LoadChanges returns the newest limit records with At >= since,
	// oldest first.
	LoadChanges(since time.Time, limit int) ([]changeRecord, error)
}

// healthyStore is the part of a store that persists last-healthy marks.
type healthyStore interface {
	SaveHealthy(map[string]healthyRecord) error
	LoadHealthy(limit int) (map[string]healthyRecord, error)
}

var (
	_ changeStore  = (*diskIncidents)(nil)
	_ healthyStore = (*diskIncidents)(nil)
)

// persistedKinds are the kinds whose changes are kept across restarts:
// workloads, config, services, policy, access and nodes. Pods, replica
// sets and other controller bookkeeping are left out; they change in
// bulk and a restart rebuilds them from the cluster.
var persistedKinds = map[inventory.Kind]bool{
	kube.KindJob: true, kube.KindHPA: true, kube.KindIngress: true,
	// What grants pods their permissions: an edit of a role's rules
	// is a cause the access rules name, and the list after a restart
	// shows only the rules as they are now.
	kube.KindRole: true, kube.KindClusterRole: true,
	kube.KindRoleBinding: true, kube.KindClusterRoleBinding: true,
}

// deletionKinds are the built-in kinds, besides persistedKinds, whose
// deletion can be the cause or the root of a failure: storage, API
// extensions, scheduling and admission. Their other changes stay
// unsaved. Controller bookkeeping (pods, replica sets, controller
// revisions, endpoint slices, leases, volume attachments, events) and
// kwatch's own derived kinds come and go in bulk and are left out.
var deletionKinds = map[inventory.Kind]bool{
	kube.KindPVC: true, kube.KindPV: true, kube.KindCRD: true,
	kube.KindAPIService: true, kube.KindPriorityClass: true,
	kube.KindRuntimeClass: true, kube.KindIngressClass: true,
	kube.KindQuota: true, kube.KindPDB: true, kube.KindHelmRelease: true,
	"csidriver": true, "validatingadmissionpolicy": true,
	"validatingadmissionpolicybinding": true,
}

func init() {
	for kind := range fingerprintAttributes {
		persistedKinds[kind] = true
	}
}

// persistsChange reports whether a change is kept across restarts: a
// real edit, creation or deletion of a persisted kind, or the deletion
// of an object that can be a cause or a root (persistsDeletion). A
// deleted binding, role or secret is often the cause a failure is
// explained by, and nothing lists it again after a restart. A change
// without field edits is a status write.
func persistsChange(change inventory.Change) bool {
	if change.Deleted && persistsDeletion(change.Entity) {
		return true
	}
	if persistedKinds[change.Entity.Kind] {
		return len(change.Fields) > 0 || change.Created || change.Deleted
	}
	// A custom resource keeps only its field edits: an operator's object
	// that fails after its spec was edited is its own cause, and nothing
	// lists the edit again after a restart. Its creations and status
	// writes churn (certificate requests, node claims, backups) and would
	// crowd real edits out of the restored history.
	return change.Entity.Group != "" && len(change.Fields) > 0
}

// persistsDeletion reports a deletion worth keeping across a restart:
// of a persisted kind, of a deletionKinds kind, or of a custom resource
// (an operator's object, a Gateway route), which may be what its
// workloads fail without. Bookkeeping kinds are left out, so their
// churn never crowds real edits out of the restored history.
func persistsDeletion(id inventory.EntityID) bool {
	return persistedKinds[id.Kind] || deletionKinds[id.Kind] ||
		id.Group != ""
}

// AppendChanges implements changeStore in one transaction.
func (d *diskIncidents) AppendChanges(records []changeRecord) error {
	batch := make([]storage.Entry[changeRecord], 0, len(records))
	for _, record := range records {
		record.V = recordVersion
		batch = append(batch, storage.Entry[changeRecord]{
			Entity: changeStream, At: record.Change.At, Value: record,
		})
	}
	return storage.ChangeLog[changeRecord](d.store).AppendAll(batch)
}

// LoadChanges implements changeStore. Records of an unknown version
// and records without an entity are skipped.
func (d *diskIncidents) LoadChanges(
	since time.Time, limit int,
) ([]changeRecord, error) {
	var out []changeRecord
	err := storage.ChangeLog[changeRecord](d.store).Range(changeStream,
		since, time.Time{}, func(_ time.Time, record changeRecord) error {
			if record.V >= 1 && record.V <= recordVersion &&
				!record.Change.Entity.IsZero() {
				out = append(out, record)
			}
			return nil
		})
	if over := len(out) - limit; limit > 0 && over > 0 {
		out = out[over:]
	}
	return out, err
}

func (d *diskIncidents) healthy() storage.Keyed[healthyRecord] {
	return storage.StateValues[healthyRecord](d.store)
}

// SaveHealthy implements healthyStore. A record names only what
// changed: a zero mark or nil Served keeps the stored one, and served
// revisions are merged into the stored ones unless the record replaces
// them (served.go). A record expires healthyRetention after its mark
// or inventory.ServedRetention after its newest served revision,
// whichever is later; one left with neither is deleted.
func (d *diskIncidents) SaveHealthy(
	records map[string]healthyRecord,
) error {
	items := make(map[string]storage.Item[healthyRecord], len(records))
	var empty []string
	for entity, record := range records {
		key := healthyKeyPrefix + entity
		if record.readsStored() {
			stored, _, err := d.healthy().Get(key)
			if err != nil {
				return err
			}
			record = onStored(stored, record)
		}
		if record.forget {
			record.Served = nil
		}
		if record.Mark.At.IsZero() && len(record.Served) == 0 {
			empty = append(empty, key)
			continue
		}
		record.V, record.forget, record.replace = recordVersion, false, false
		items[key] = storage.Item[healthyRecord]{
			Value: record, Expires: record.expires(),
		}
	}
	if err := d.healthy().DeleteMany(empty); err != nil {
		return err
	}
	return d.healthy().PutAll(items)
}

// LoadHealthy implements healthyStore: the newest limit records, keyed
// by entity, newest by their mark or served revision. Zero loads all.
func (d *diskIncidents) LoadHealthy(
	limit int,
) (map[string]healthyRecord, error) {
	all := map[string]healthyRecord{}
	err := d.healthy().Range(healthyKeyPrefix,
		func(key string, record healthyRecord) error {
			if record.V >= 1 && record.V <= recordVersion {
				all[key[len(healthyKeyPrefix):]] = record
			}
			return nil
		})
	return boundHealthy(all, limit, nil), err
}

// boundHealthy keeps at most limit of records, keyed by entity: those
// first reports first, then the newest by their mark or served
// revision. A limit of zero or less keeps all; first may be nil.
func boundHealthy(
	records map[string]healthyRecord, limit int, first func(string) bool,
) map[string]healthyRecord {
	if limit <= 0 || len(records) <= limit {
		return records
	}
	keys := make([]string, 0, len(records))
	for key := range records {
		keys = append(keys, key)
	}
	ahead := func(key string) bool { return first != nil && first(key) }
	sort.Slice(keys, func(i, j int) bool {
		if a, b := ahead(keys[i]), ahead(keys[j]); a != b {
			return a
		}
		return records[keys[i]].latest().After(records[keys[j]].latest())
	})
	for _, key := range keys[limit:] {
		delete(records, key)
	}
	return records
}
