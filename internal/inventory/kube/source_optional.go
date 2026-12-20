package kube

import (
	"context"
	"sort"
	"sync/atomic"

	"k8s.io/client-go/informers"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/kubeclient"
)

// coreResources are the kinds heap pressure never stops: pods and nodes,
// the workloads that own pods, and namespaces (scope reads them). Events
// and the dynamic kinds have their own paths. Every other typed kind is
// optional: it widens detection but no failure story needs it.
var coreResources = map[Resource]bool{
	{Name: "pods"}:                        true,
	{Name: "nodes"}:                       true,
	{Name: "namespaces"}:                  true,
	{Group: "apps", Name: "deployments"}:  true,
	{Group: "apps", Name: "replicasets"}:  true,
	{Group: "apps", Name: "statefulsets"}: true,
	{Group: "apps", Name: "daemonsets"}:   true,
	{Group: "batch", Name: "jobs"}:        true,
	{Group: "batch", Name: "cronjobs"}:    true,
}

// optionalWatch is one optional kind's informer, which heap pressure can
// stop and later rebuild: an informer cannot run again, so each resume
// builds a new one. The watchState and the synced function stay the same
// objects, reading whichever run is current.
type optionalWatch struct {
	reg   registration
	state *watchState
	run   atomic.Pointer[optionalRun]
	shed  atomic.Bool
	// ids are the entities the stopped informer held; the next run
	// reports the ones it no longer lists as gone. Guarded by optMu.
	ids []inventory.EntityID
}

// optionalRun is one built informer of an optional kind.
type optionalRun struct {
	factory  informers.SharedInformerFactory
	informer cache.SharedIndexInformer
	handle   cache.ResourceEventHandlerRegistration
	progress func() string
	cancel   context.CancelFunc
}

// register wires one registration: an optional kind gets its own
// factory so it can be stopped alone, every other kind shares the
// source's factory.
func (s *Source) register(r registration) error {
	if coreResources[r.resource] {
		return s.registerShared(r)
	}
	o := &optionalWatch{reg: r}
	o.state = &watchState{
		resource: r.resource, required: r.required(), now: s.cfg.Now,
		hasSynced:   func() bool { return o.synced() },
		lastVersion: func() string { return o.version() },
		paused:      o.shed.Load,
	}
	if err := s.buildOptional(o); err != nil {
		return err
	}
	s.watches = append(s.watches, o.state)
	s.optionals = append(s.optionals, o)
	s.synced[r.schema.Kind()] = o.synced
	return nil
}

func (s *Source) registerShared(r registration) error {
	informer := r.informer(s.factory)
	// A panicking translator must not stop the informer from
	// delivering later updates; SafeEventHandler counts and logs it.
	handle, err := informer.AddEventHandler(s.handlerOf(r))
	if err != nil {
		return err
	}
	err = s.track(r.resource, r.required(), informer, handle)
	if err != nil {
		return err
	}
	s.synced[r.schema.Kind()] = handle.HasSynced
	return nil
}

func (s *Source) handlerOf(r registration) cache.ResourceEventHandler {
	return kubeclient.SafeEventHandler("inventory", r.resource.Name,
		translatorHandler(s.context, &s.listed,
			joinTranslator(r, s.cfg, s.join), s.cfg.Submit, s.cfg.Now))
}

func (o *optionalWatch) synced() bool {
	run := o.run.Load()
	return run != nil && run.handle.HasSynced()
}

func (o *optionalWatch) version() string {
	if run := o.run.Load(); run != nil {
		return run.progress()
	}
	return ""
}

// buildOptional builds a new informer for o and makes it the current
// run. It does not start it.
func (s *Source) buildOptional(o *optionalWatch) error {
	factory := informers.NewSharedInformerFactoryWithOptions(
		s.cfg.Client, s.cfg.Resync, informers.WithTransform(s.transform))
	informer := o.reg.informer(factory)
	handle, err := informer.AddEventHandler(s.handlerOf(o.reg))
	if err != nil {
		return err
	}
	err = informer.SetWatchErrorHandlerWithContext(
		func(ctx context.Context, r *cache.Reflector, err error) {
			o.state.record(err)
			cache.DefaultWatchErrorHandler(ctx, r, err)
		})
	if err != nil {
		return err
	}
	o.run.Store(&optionalRun{
		factory: factory, informer: informer, handle: handle,
		progress: s.progressOf(o.reg.resource, informer),
	})
	return nil
}

// startOptionals starts the optional informers built by NewSource.
func (s *Source) startOptionals(ctx context.Context) {
	s.optMu.Lock()
	defer s.optMu.Unlock()
	for _, o := range s.optionals {
		if run := o.run.Load(); run != nil {
			run.start(ctx)
		}
	}
}

func (r *optionalRun) start(ctx context.Context) {
	ctx, r.cancel = context.WithCancel(ctx)
	r.factory.Start(ctx.Done())
}

// stopOptionals ends the optional informers and the reconcile goroutines
// when the source stops.
func (s *Source) stopOptionals() {
	s.optMu.Lock()
	for _, o := range s.optionals {
		if run := o.run.Swap(nil); run != nil && run.cancel != nil {
			run.cancel()
			run.factory.Shutdown()
		}
	}
	s.optMu.Unlock()
	s.optWG.Wait()
}

// OptionalKinds lists the resources heap pressure may stop, sorted.
func (s *Source) OptionalKinds() []string {
	out := make([]string, 0, len(s.optionals))
	for _, o := range s.optionals {
		out = append(out, o.reg.resource.Name)
	}
	sort.Strings(out)
	return out
}

// ShedKinds lists the optional resources now stopped, sorted.
func (s *Source) ShedKinds() []string {
	var out []string
	for _, o := range s.optionals {
		if o.shed.Load() {
			out = append(out, o.reg.resource.Name)
		}
	}
	sort.Strings(out)
	return out
}
