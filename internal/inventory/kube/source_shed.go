package kube

import (
	"context"
	"sort"

	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Shed stops the informers of the optional kinds to give their memory
// back, and returns the kinds it stopped (sorted; empty when they were
// already stopped). The model keeps what it learned, but a stopped kind
// reports not synced and not verifiable, so no detector concludes
// anything from it until Resume. Pods, nodes, workloads and events keep
// running.
func (s *Source) Shed() []string {
	s.optMu.Lock()
	defer s.optMu.Unlock()
	var stopped []string
	for _, o := range s.optionals {
		if o.shed.Load() {
			continue
		}
		o.shed.Store(true)
		run := o.run.Swap(nil)
		if run == nil {
			continue
		}
		o.ids = describedIDs(o.reg, run.informer.GetStore())
		if run.cancel != nil {
			run.cancel()
			run.factory.Shutdown()
		}
		stopped = append(stopped, o.reg.resource.Name)
	}
	sort.Strings(stopped)
	return stopped
}

// Resume starts the stopped optional informers again, each a new one.
// Once a rebuilt informer has listed, the entities the old one held and
// the new one does not list are reported gone: they were deleted while
// the kind was stopped. It returns the kinds it restarted, sorted.
func (s *Source) Resume() []string {
	ctx := s.context()
	if ctx.Err() != nil {
		return nil
	}
	s.optMu.Lock()
	defer s.optMu.Unlock()
	var resumed []string
	for _, o := range s.optionals {
		if !o.shed.Load() {
			continue
		}
		if err := s.buildOptional(o); err != nil {
			continue
		}
		run := o.run.Load()
		run.start(ctx)
		old := o.ids
		o.ids = nil
		o.shed.Store(false)
		s.optWG.Add(1)
		go s.reconcile(ctx, o, run, old)
		resumed = append(resumed, o.reg.resource.Name)
	}
	sort.Strings(resumed)
	return resumed
}

// reconcile reports gone what a rebuilt informer no longer lists.
func (s *Source) reconcile(
	ctx context.Context, o *optionalWatch, run *optionalRun,
	old []inventory.EntityID,
) {
	defer s.optWG.Done()
	if !cache.WaitForCacheSync(ctx.Done(), run.handle.HasSynced) {
		return
	}
	listed := map[inventory.EntityID]bool{}
	for _, id := range describedIDs(o.reg, run.informer.GetStore()) {
		listed[id] = true
	}
	now := s.cfg.Now()
	var gone []inventory.Observation
	for _, id := range old {
		if !listed[id] {
			gone = append(gone, goneObservation(id, now))
		}
	}
	if len(gone) > 0 {
		s.cfg.Submit(ctx, gone...)
	}
}

// describedIDs names the entities a store's objects describe.
func describedIDs(
	r registration, store cache.Store,
) []inventory.EntityID {
	objects := store.List()
	ids := make([]inventory.EntityID, 0, len(objects))
	for _, obj := range objects {
		if desc, ok := r.schema.Describe(obj); ok {
			ids = append(ids, desc.ID)
		}
	}
	return ids
}
