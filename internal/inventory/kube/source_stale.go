package kube

import (
	"sort"
	"strconv"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// progressOf is the mark a watch of resource compares to tell that a
// list or watch got through after a failure: the informer's resource
// version and, with SourceConfig.Answered, the number of lists and
// watches the API server answered. The count matters for kinds that
// rarely change (storage classes, webhook configurations): a relist
// after a blip returns the version the informer already had, so the
// version alone would leave the kind stale until one of its objects
// changed.
func (s *Source) progressOf(
	resource Resource, informer interface{ LastSyncResourceVersion() string },
) func() string {
	answered := s.cfg.Answered
	if answered == nil {
		return informer.LastSyncResourceVersion
	}
	return func() string {
		return informer.LastSyncResourceVersion() + "/" +
			strconv.FormatUint(answered(resource.Group, resource.Name), 10)
	}
}

// noteFailure starts, or restarts, the run of failures of a synced watch.
// A run that began at an older resource version ended when a list or watch
// got through (the version moved). The caller holds w.mu.
func (w *watchState) noteFailure() {
	version := w.lastVersion()
	if w.failingSince.IsZero() || version != w.failVersion {
		w.failingSince, w.failVersion = w.now(), version
	}
}

// stale reports whether a synced watch has failed without a single list or
// watch getting through for at least bound: the cache holds what was true
// when the watch broke, and nothing says it still is. A moved resource
// version means the watch works again.
func (w *watchState) stale(now time.Time, bound time.Duration) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.failingSince.IsZero() {
		return false
	}
	if w.lastVersion() != w.failVersion {
		w.noteResync(now, bound)
		w.failingSince = time.Time{}
		return false
	}
	return now.Sub(w.failingSince) >= bound
}

// maxResyncs bounds the resync times a watch keeps: only recent ones
// can stamp what a relist delivered.
const maxResyncs = 8

// noteResync records the end of a stale run: a list or watch got through
// after at least bound of failures. The objects it delivered carry this
// time, not the time their problems began. The caller holds w.mu.
func (w *watchState) noteResync(now time.Time, bound time.Duration) {
	if now.Sub(w.failingSince) < bound {
		return
	}
	w.resynced = append(w.resynced, now)
	if len(w.resynced) > maxResyncs {
		w.resynced = w.resynced[len(w.resynced)-maxResyncs:]
	}
}

// Resynced lists, oldest first, the times a stale watch got through
// again. After one, the objects the relist delivered are stamped with
// the time of the list, so the root cause layer reads a start at one as
// when kwatch heard of it, as at the start of kwatch
// (explain.Snapshot.Resynced). A resync is noticed when the staleness is
// next read, which the detectors do on every evaluation.
func (s *Source) Resynced() []time.Time {
	var out []time.Time
	for _, w := range s.watches {
		w.stale(s.cfg.Now(), s.cfg.OptionalSyncTimeout)
		w.mu.Lock()
		out = append(out, w.resynced...)
		w.mu.Unlock()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	return out
}

// Stale lists the synced resources whose watch keeps failing: no list or
// watch got through for OptionalSyncTimeout. They are still synced and
// readiness does not change; health shows them as degraded so a cluster
// that stopped answering is not mistaken for a quiet one. A resource
// whose access was refused is listed by Unavailable instead.
func (s *Source) Stale() []SourceStatus {
	now := s.cfg.Now()
	var out []SourceStatus
	for _, w := range s.watches {
		if w.hasSynced() && w.stale(now, s.cfg.OptionalSyncTimeout) {
			out = append(out, SourceStatus{
				Resource: w.resource.Name, Group: w.resource.Group,
				Required: w.required, Reason: ReasonSyncFailed,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Resource < out[j].Resource
	})
	return out
}

// Fresh reports whether kind can be observed now and its watch still
// gets through: it is verifiable and not stale (see Stale). The detection
// registry reads it (Registry.SetFresh) so a detector that would raise
// from the passage of time alone stays undecided over a cache that
// stopped moving. Kinds no watch lists are fresh. A dynamic kind is
// fresh unless a synced watch of it is stale (KindState.Stale): whether
// it is verifiable is for Synced and Verifiable to say.
func (s *Source) Fresh(kind inventory.Kind) bool {
	listed := kind
	if listed == KindContainer {
		listed = KindPod
	}
	resource, typed := resourceOfKind()[listed]
	if !typed {
		state, ok := s.dynamicState(kind)
		return !ok || !state.Stale
	}
	if !s.Verifiable(kind) {
		return false
	}
	now := s.cfg.Now()
	for _, w := range s.watches {
		if w.resource == resource && w.hasSynced() {
			return !w.stale(now, s.cfg.OptionalSyncTimeout)
		}
	}
	return true
}

// Current reports whether kind can be observed and its cache is still
// being kept: verifiable and fresh. A watch that keeps failing leaves
// the cache as it was when the watch broke, so an absent object, a
// finished incident or a kind that looks healthy read from it proves
// nothing until a list or watch gets through again. Decisions that
// conclude from absence or health read Current, not Verifiable.
func (s *Source) Current(kind inventory.Kind) bool {
	return s.Verifiable(kind) && s.Fresh(kind)
}

// CurrentObject is Current for one object: VerifiableObject, and its
// kind's watch not stale.
func (s *Source) CurrentObject(id inventory.EntityID) bool {
	return s.VerifiableObject(id) && s.Fresh(id.Kind)
}
