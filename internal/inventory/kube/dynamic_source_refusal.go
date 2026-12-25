package kube

import (
	"context"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/cache"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/metrics"
	"github.com/abahmed/kwatch/internal/safego"
)

// Dynamic kind reason codes, in addition to the Reason* codes of
// source_sync.go.
const (
	// ReasonWatchBudget marks a type left out by the watch budget.
	ReasonWatchBudget = "watch_budget_exceeded"
	// ReasonObjectCap marks a type with objects left out by a cap.
	ReasonObjectCap = "object_cap_reached"
)

// KindState is what the dynamic source knows of one entity kind, over
// every resource type of that kind.
type KindState struct {
	// Synced is true when every type of the kind has listed and reports
	// every object, so an object missing from the model does not exist.
	Synced bool
	// Reason is a bounded code for why the kind is not synced.
	// ReasonObjectCap means nothing else is wrong with it.
	Reason string
	// Stale is set when a synced watch of the kind keeps failing without
	// a list or watch getting through (see dynamicStaleAfter). Synced
	// stays true: like a stale typed kind, it affects Source.Fresh, not
	// readiness or Verifiable.
	Stale bool
}

// KindState reports the state of kind and whether the dynamic source
// watches, or tried to watch, any resource type of it. A type it never
// read that only shares the name of a tool's kind (namesake) is no gap
// in what is known of that kind.
func (d *DynamicSource) KindState(kind inventory.Kind) (KindState, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	found, reason, stale := false, "", false
	note := func(r string) {
		found = true
		reason = kindReason(reason, r)
	}
	now := d.failureNow()
	for _, w := range d.running {
		if w.kind != kind {
			continue
		}
		reason, failing := d.watchReason(w, now)
		stale = stale || failing
		if reason == "" {
			found = true
		} else {
			note(reason)
		}
	}
	for _, issue := range d.unread(kind) {
		note(issue.reason)
	}
	return KindState{
		Synced: found && reason == "", Reason: reason, Stale: stale,
	}, found
}

// unread lists the types of kind that are not watched now. A namesake
// counts only when it was read before: its objects are in the model. The
// caller holds d.mu.
func (d *DynamicSource) unread(kind inventory.Kind) []kindIssue {
	var out []kindIssue
	for gvr, f := range d.refused {
		read := f.kept != nil && f.kept.hasSynced()
		if f.kind == kind && (read || !namesake(gvr, kind)) {
			out = append(out, f.kindIssue)
		}
	}
	for gvr, issue := range d.left {
		if issue.kind == kind && !namesake(gvr, kind) {
			out = append(out, issue)
		}
	}
	return out
}

// watchReason is why a running watch leaves its kind not synced ("" when
// nothing does), and whether it is a synced watch gone stale. An unsynced
// watch failing past the bound has failed, not still pending. The caller
// holds d.mu.
func (d *DynamicSource) watchReason(
	w *dynamicWatch, now time.Time,
) (reason string, stale bool) {
	failing := d.staleLocked(w, now)
	synced := w.hasSynced()
	switch {
	case !synced && failing:
		return ReasonSyncFailed, false
	case !synced:
		return ReasonSyncPending, false
	case w.takingOver():
		return ReasonSyncPending, failing
	case w.admission.capped():
		return ReasonObjectCap, failing
	}
	return "", failing
}

// kindReason keeps the first reason a kind is not synced, except that any
// other reason replaces ReasonObjectCap.
func kindReason(current, next string) string {
	if current == "" || current == ReasonObjectCap {
		return next
	}
	return current
}

// ObjectRefused reports whether an object cap left id out of a running
// watch of its kind, so the model does not follow it.
func (d *DynamicSource) ObjectRefused(id inventory.EntityID) bool {
	key := id.Name
	if id.Namespace != "" {
		key = id.Namespace + "/" + id.Name
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, w := range d.running {
		if w.kind == id.Kind && w.admission.leftOut(key) {
			return true
		}
	}
	return false
}

// refuse stops a watch the API refused, so its reflector does not retry
// until the safety timer re-discovers it. Only a NotFound refusal means
// the type is gone and reports its entities gone. A permission refusal
// keeps them: the objects most likely still exist, and the kind stays
// not verifiable until a restarted watch has synced. An error from a
// watch that is no longer the running one (refused, retired or replaced
// already) is ignored.
func (d *DynamicSource) refuse(
	gvr schema.GroupVersionResource, w *dynamicWatch, err error,
) {
	reason := syncFailureReason(err)
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running[gvr] != w {
		return
	}
	// One summary line per discovery pass names every refused type (see
	// logRefused); a line per type would repeat at every retry.
	klog.V(2).InfoS("resource type unavailable; retried at a later "+
		"rediscovery", "component", "inventory", "operation", "watch",
		"resource", gvr.String(), "reason", reason)
	d.noteRefusal(gvr, reason)
	registry := metrics.DefaultRegistry()
	registry.OptionalAPIUnavailable.Add(1)
	if !w.hasSynced() {
		registry.WatcherSyncFailures.Add(1)
	}
	w.cancel()
	delete(d.running, gvr)
	f := &refusal{kindIssue: kindIssue{w.kind, reason}}
	d.refused[gvr] = f
	if !apierrors.IsNotFound(err) {
		f.kept = w
		return
	}
	// The caller is the watch's own reflector, which the informer
	// goroutine (counted in wg) runs, so the retire cannot wait here.
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		safego.Do("dynamic-retire", func() { d.retire(w.parent, w) })
	}()
}

// retire waits for a cancelled informer to stop, so no late notification
// can follow, then reports every object it admitted as gone: the
// resource type is no longer served, and entities left in the model
// would never be updated or resolved again.
func (d *DynamicSource) retire(ctx context.Context, w *dynamicWatch) {
	if !stopped(ctx, w.done) {
		return
	}
	d.reportGone(ctx, w, w.admission.dropMissing(
		func(string) bool { return false }))
}

// takeOver waits for a restarted watch to sync, then reports gone the
// objects the previous watch admitted that no longer exist.
func (d *DynamicSource) takeOver(ctx context.Context, w *dynamicWatch) {
	defer close(w.handedOver)
	if !cache.WaitForCacheSync(ctx.Done(), w.hasSynced) {
		return
	}
	d.reportGone(ctx, w, w.admission.dropMissing(func(key string) bool {
		_, exists, err := w.store.GetByKey(key)
		return exists || err != nil
	}))
}

func (d *DynamicSource) reportGone(
	ctx context.Context, w *dynamicWatch, objects []any,
) {
	now := d.cfg.Now()
	var observations []inventory.Observation
	for _, obj := range objects {
		observations = append(observations,
			w.translator.Deleted(obj, now)...)
	}
	if len(observations) > 0 {
		d.cfg.Submit(ctx, observations...)
	}
}

// panicked handles an informer whose goroutine panicked. An informer
// cannot be run again, so the watch is parked like a refused one: its
// entities stay in the model, the kind reports not synced, and after a
// backoff the next discovery pass builds a new informer that takes the
// old watch over. Consecutive panics of one type back off further; a
// watch that lived for a full backoff period starts the count again. A
// panic of a watch that is no longer the running one is ignored.
func (d *DynamicSource) panicked(
	gvr schema.GroupVersionResource, w *dynamicWatch, err error,
	ranFor time.Duration,
) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.running[gvr] != w {
		return
	}
	if d.panics == nil {
		d.panics = make(map[schema.GroupVersionResource]int)
	}
	if ranFor >= safego.RestartMaximum {
		d.panics[gvr] = 0
	}
	d.panics[gvr]++
	wait := safego.Backoff(d.panics[gvr])
	klog.ErrorS(err, "dynamic watch stopped; rebuilding it",
		"component", "inventory", "operation", "watch",
		"resource", gvr.String(), "retryIn", wait)
	metrics.DefaultRegistry().WatcherSyncFailures.Add(1)
	w.cancel()
	delete(d.running, gvr)
	d.refused[gvr] = &refusal{
		kindIssue: kindIssue{w.kind, ReasonSyncFailed}, kept: w,
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		safego.Do("dynamic-rebuild", func() {
			if d.cfg.RestartWait(w.parent, wait) {
				d.retryRefused()
				d.requestDiscovery()
			}
		})
	}()
}
