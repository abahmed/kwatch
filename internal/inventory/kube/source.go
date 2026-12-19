package kube

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/informers"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/metadata"
	"k8s.io/client-go/tools/cache"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/kubeclient"
)

// Submit delivers observations to the pipeline.
type Submit func(ctx context.Context, observations ...inventory.Observation)

// SourceConfig configures the Kubernetes source.
type SourceConfig struct {
	Client kubernetes.Interface
	Resync time.Duration
	Now    func() time.Time
	Submit Submit
	// Maintenance names the maintenance annotations; zero disables them.
	Maintenance MaintenanceAnnotations
	// OptionalSyncTimeout bounds how long WaitForSync waits for optional
	// kinds; zero means DefaultOptionalSyncTimeout.
	OptionalSyncTimeout time.Duration
	// Dynamic, when set, answers Synced and Verifiable for the kinds the
	// typed informers do not watch (normally the DynamicSource).
	Dynamic DynamicKinds
	// DisableSecrets leaves Secrets unwatched (watch.secrets: false).
	// Secret is then never synced or verifiable, so checks that need
	// Secrets report that they cannot verify instead of guessing.
	DisableSecrets bool
	// DisableConfigMaps leaves ConfigMaps unwatched (watch.configmaps:
	// false), with the same effect on the checks that need them.
	DisableConfigMaps bool
	// Metadata, when set, watches the labels of Helm's release Secrets
	// (helm_release_source.go). Nil leaves Helm releases unwatched.
	Metadata metadata.Interface
	// DigestKey keys the Secret and ConfigMap value digests. Pass the same
	// stored key after a restart so digests stay comparable and downtime
	// changes are found; empty uses a random per-process key.
	DigestKey []byte
	// Answered, when set, counts the lists and watches of a resource
	// the API server answered with success (kubeclient.Answers.Count).
	// A watch that failed is working again as soon as the count moves,
	// even when its resource version does not.
	Answered func(group, resource string) uint64
	// Model, when set, is read by the ConfigMap join to tell whether
	// another source still describes an endpoint it stops naming.
	Model inventory.Reader
}

// DynamicKinds reports the state of dynamically watched kinds.
type DynamicKinds interface {
	KindState(kind inventory.Kind) (KindState, bool)
	// ObjectRefused reports an existing object an object cap left out.
	ObjectRefused(id inventory.EntityID) bool
}

// mode is the watch mode of a typed registration.
func (r registration) mode() WatchMode {
	if hashedResources[r.resource] {
		return WatchHashed
	}
	return WatchFull
}

// InformerTransform is the transform every typed informer applies before
// it caches an object, keyed for the Secret and ConfigMap digests. The
// memory tests use it to measure what the cache really holds.
func InformerTransform(digestKey []byte) cache.TransformFunc {
	return newTransform(NewDigester(digestKey))
}

// newTransform keeps informer caches small and free of secret material:
// Secret and ConfigMap values are replaced by digests keyed with d. A
// panic is contained (see guardTransform).
func newTransform(d Digester) cache.TransformFunc {
	return guardTransform("", trimTransform(d))
}

// guardTransform contains a panic of a transform: the object is cached as
// a stub that keeps only its identity, the same stub a kind over its
// object cap gets, and the panic is counted and shown on /health as
// handler_panics. resource names the kind; empty names it by Go type.
func guardTransform(
	resource string, transform cache.TransformFunc,
) cache.TransformFunc {
	return kubeclient.SafeTransform(
		"inventory", resource, transform, newCappedStub)
}

func trimTransform(d Digester) cache.TransformFunc {
	return func(obj any) (any, error) {
		obj, err := TrimToLatestManager(obj)
		if err != nil {
			return obj, err
		}
		dropLastAppliedTyped(obj)
		switch o := obj.(type) {
		case *corev1.Pod:
			trimPod(o)
		case *corev1.Node:
			trimNode(o)
		case *corev1.Secret:
			return d.HashSecretData(obj)
		case *corev1.ConfigMap:
			return d.HashConfigMapData(obj)
		}
		return obj, nil
	}
}

// dropLastAppliedTyped removes the kubectl last-applied copy of an object
// from its annotations. It repeats the whole object, so keeping it in the
// cache can double what the cache holds; nothing reads it.
func dropLastAppliedTyped(obj any) {
	meta, ok := obj.(metav1.Object)
	if !ok {
		return
	}
	annotations := meta.GetAnnotations()
	if _, found := annotations[lastAppliedAnnotation]; found {
		delete(annotations, lastAppliedAnnotation)
		meta.SetAnnotations(annotations)
	}
}

// Source streams observations from Kubernetes informers.
type Source struct {
	cfg     SourceConfig
	factory informers.SharedInformerFactory
	// scaleEvents hold the Normal autoscaler events (event_autoscaler.go).
	scaleEvents []informers.SharedInformerFactory
	synced      map[inventory.Kind]cache.InformerSynced
	watches     []*watchState
	// disabled are the resources configuration turned off.
	disabled []registration
	// helm is the Helm release Secret watch; nil when not watched.
	helm    cache.SharedIndexInformer
	started chan struct{}
	// lifecycle is the Run context. Handlers submit with it, so a handler
	// blocked on a full pipeline returns when the source stops.
	lifecycle atomic.Pointer[context.Context]
	// syncExpired is set once the optional sync wait has elapsed.
	syncExpired atomic.Bool
	// syncedAt is when WaitForSync first saw every kind settle, in Unix
	// nanoseconds; zero before (see SyncedAt).
	syncedAt atomic.Int64
	// listed counts the objects of initial lists handed to the model
	// (see SyncProgress).
	listed atomic.Int64
}

// NewSource registers an informer and handler for every schema.
func NewSource(cfg SourceConfig) (*Source, error) {
	if cfg.Client == nil || cfg.Submit == nil || cfg.Now == nil {
		return nil, errors.New("kube source: incomplete configuration")
	}
	if cfg.OptionalSyncTimeout <= 0 {
		cfg.OptionalSyncTimeout = DefaultOptionalSyncTimeout
	}
	factory := informers.NewSharedInformerFactoryWithOptions(
		cfg.Client, cfg.Resync,
		informers.WithTransform(newTransform(NewDigester(cfg.DigestKey))),
	)
	s := &Source{
		cfg: cfg, factory: factory,
		synced:  make(map[inventory.Kind]cache.InformerSynced),
		started: make(chan struct{}),
	}
	join := NewConfigJoin().WithModel(cfg.Model)
	for _, r := range registrations() {
		if cfg.disables(r.resource) {
			s.disabled = append(s.disabled, r)
			continue
		}
		informer := r.informer(factory)
		// A panicking translator must not stop the informer from
		// delivering later updates; SafeEventHandler counts and logs it.
		handler := kubeclient.SafeEventHandler("inventory", r.resource.Name,
			translatorHandler(s.context, &s.listed,
				joinTranslator(r, cfg, join),
				cfg.Submit, cfg.Now))
		handle, err := informer.AddEventHandler(handler)
		if err != nil {
			return nil, err
		}
		err = s.track(r.resource, r.required(), informer, handle)
		if err != nil {
			return nil, err
		}
		s.synced[r.schema.Kind()] = handle.HasSynced
	}
	if err := s.watchHelmReleases(); err != nil {
		return nil, err
	}
	if err := s.watchEvents(factory); err != nil {
		return nil, err
	}
	return s, nil
}

// watchEvents registers the Warning event informer and the autoscaler
// event factories.
func (s *Source) watchEvents(factory informers.SharedInformerFactory) error {
	events := warningEventInformer(factory)
	handle, err := events.AddEventHandler(kubeclient.SafeEventHandler(
		"inventory", eventsResource.Name, s.eventHandler()))
	if err != nil {
		return err
	}
	if err := s.track(eventsResource, false, events, handle); err != nil {
		return err
	}
	s.synced[KindEvent] = handle.HasSynced
	s.scaleEvents, err = scaleEventFactories(s.cfg, s.eventHandler())
	return err
}

// context returns the Run context, or a cancelled context before Run.
func (s *Source) context() context.Context {
	if ctx := s.lifecycle.Load(); ctx != nil {
		return *ctx
	}
	return cancelledContext
}

// eventHandler records Warning events as notes. Deleting an Event object
// (expiry) keeps the note: the evidence outlives the event.
func (s *Source) eventHandler() cache.ResourceEventHandler {
	note := func(obj any) {
		if observation, ok := EventNote(obj, s.cfg.Now()); ok {
			s.cfg.Submit(s.context(), observation)
		}
	}
	return cache.ResourceEventHandlerFuncs{
		AddFunc:    note,
		UpdateFunc: func(_, new any) { note(new) },
	}
}

// Run starts the informers and blocks until ctx ends and every informer
// has stopped.
func (s *Source) Run(ctx context.Context) {
	s.lifecycle.Store(&ctx)
	s.factory.Start(ctx.Done())
	for _, f := range s.scaleEvents {
		f.Start(ctx.Done())
	}
	helm := s.runHelm(ctx)
	close(s.started)
	<-ctx.Done()
	<-helm
	s.factory.Shutdown()
	for _, f := range s.scaleEvents {
		f.Shutdown()
	}
}

// Synced reports whether a kind has completed its initial list. Kinds
// without an informer are never synced. Detectors and rules must treat an
// unsynced kind as unknown: skip it, never create or resolve an incident
// from its absence.
func (s *Source) Synced(kind inventory.Kind) bool {
	if s.isDisabled(kind) {
		return false
	}
	if fn, ok := s.typedSynced(kind); ok {
		return fn()
	}
	state, ok := s.dynamicState(kind)
	return ok && state.Synced
}

func (s *Source) typedSynced(kind inventory.Kind) (cache.InformerSynced, bool) {
	fn, ok := s.synced[kind]
	if !ok && kind == KindContainer {
		// Containers are described with their pods.
		fn, ok = s.synced[KindPod]
	}
	return fn, ok
}

func (s *Source) dynamicState(kind inventory.Kind) (KindState, bool) {
	if s.cfg.Dynamic == nil {
		return KindState{}, false
	}
	return s.cfg.Dynamic.KindState(kind)
}

// Verifiable reports whether the source can currently observe kind.
// Kinds no source watches (virtual entities such as registries or
// zones) are verifiable: their state is derived, not listed. A watched
// kind that has not synced, for example because a permission is
// missing, is not; nor is a dynamic kind over a watch or object cap.
// A typed kind whose access was refused after it synced is not
// verifiable either, until a relist succeeds: its cache is stale.
func (s *Source) Verifiable(kind inventory.Kind) bool {
	if s.isDisabled(kind) {
		return false
	}
	if fn, ok := s.typedSynced(kind); ok {
		return fn() && !s.accessLost(kind)
	}
	state, ok := s.dynamicState(kind)
	return !ok || state.Synced
}

// VerifiableObject reports whether the source can currently observe id.
// A kind that is only over an object cap still reports every object it
// admitted, and one it neither admitted nor refused does not exist; only
// the refused objects are out of sight. Every other reason a kind is not
// verifiable covers all its objects.
func (s *Source) VerifiableObject(id inventory.EntityID) bool {
	if s.Verifiable(id.Kind) {
		return true
	}
	state, ok := s.dynamicState(id.Kind)
	return ok && state.Reason == ReasonObjectCap &&
		!s.cfg.Dynamic.ObjectRefused(id)
}

// isDisabled reports whether configuration turned kind's watch off.
func (s *Source) isDisabled(kind inventory.Kind) bool {
	for _, r := range s.disabled {
		if r.schema.Kind() == kind ||
			r.resource == SecretsResource && helmReleaseKind(kind) {
			return true
		}
	}
	return false
}

// Disabled lists the resources configuration turned off, with the reason
// ReasonDisabledByConfig. They are not failures: health reports them as
// not watched without degrading.
func (s *Source) Disabled() []SourceStatus {
	out := make([]SourceStatus, 0, len(s.disabled))
	for _, r := range s.disabled {
		out = append(out, SourceStatus{
			Resource: r.resource.Name, Group: r.resource.Group,
			Reason: ReasonDisabledByConfig,
		})
	}
	return out
}

// translatorHandler submits the observations a translator produces for informer
// notifications, with the context lifecycle returns at submit time.
func translatorHandler(
	lifecycle func() context.Context, listed *atomic.Int64,
	t *Translator, submit Submit, now func() time.Time,
) cache.ResourceEventHandler {
	send := func(observations []inventory.Observation) {
		if len(observations) > 0 {
			submit(lifecycle(), observations...)
		}
	}
	return cache.ResourceEventHandlerDetailedFuncs{
		AddFunc: func(obj any, initialList bool) {
			send(t.Added(obj, initialList, now()))
			if initialList {
				listed.Add(1)
			}
		},
		UpdateFunc: func(old, new any) {
			send(t.Updated(old, new, now()))
		},
		DeleteFunc: func(obj any) {
			send(t.Deleted(obj, now()))
		},
	}
}

// joinTranslator builds the translator of a registration. Pods and
// ConfigMaps share one join of the dependencies pods read from them.
func joinTranslator(
	r registration, cfg SourceConfig, join *ConfigJoin,
) *Translator {
	t := NewTranslator(withGenericAttributes(r.schema, r.mode())).
		WithMaintenance(cfg.Maintenance)
	if kind := r.schema.Kind(); kind == KindPod || kind == KindConfigMap {
		t.WithConfigJoin(join)
	}
	return t
}
