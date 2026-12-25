package kube

import (
	"context"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/safego"
)

const (
	storeEvery = time.Minute
	// maxStorePods bounds the pages read in one round.
	maxStorePods = 20
	// storeRepeat is how often a state that stands is recorded again.
	storeRepeat = 5 * time.Minute
)

// StoreRound reads what databases, caches and queues say about
// themselves, once a minute, from the metrics pages their pods or
// exporters already serve. A state is recorded on the store's pod and
// raises nothing: it only explains callers the store turns away. A
// cluster without such pages gives nothing.
type StoreRound struct {
	cfg   TrafficRoundConfig
	known map[storeKey]*standingState
}

type storeKey struct {
	pod   inventory.EntityID
	class StoreClass
}

// standingState is what the round remembers of one class of one store.
type standingState struct {
	says         string
	clear, noted time.Time
}

// NewStoreRound builds the round.
func NewStoreRound(cfg TrafficRoundConfig) *StoreRound {
	return &StoreRound{cfg: cfg, known: map[storeKey]*standingState{}}
}

// Run reads every storeEvery until ctx ends.
func (r *StoreRound) Run(ctx context.Context) {
	ticker := time.NewTicker(storeEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			safego.Do("store-metrics", func() { r.Round(ctx) })
		}
	}
}

// storeTarget is a store's pod and where its numbers are served.
type storeTarget struct {
	store, page inventory.EntityID
	product     storeProduct
}

// Round reads every store once.
func (r *StoreRound) Round(ctx context.Context) {
	if r.cfg.Paused != nil && r.cfg.Paused() {
		return
	}
	for key := range r.known {
		if !r.cfg.Model.Exists(key.pod) {
			delete(r.known, key)
		}
	}
	var out []inventory.Observation
	for _, t := range storeTargets(r.cfg.Model) {
		body, ok := readPodPage(ctx, r.cfg.Model, r.cfg.Pages, t.page,
			t.product.port, "/metrics")
		page := storePage(body)
		if !ok || page.value(t.product.alive) < 0 {
			continue // it says nothing now, not that all is well
		}
		out = append(out, r.changed(t.store, t.product.states(page))...)
	}
	if len(out) > 0 {
		r.cfg.Submit(ctx, out...)
	}
}

// storeClasses are all classes, in the order they are recorded.
var storeClasses = []StoreClass{StoreReadOnly, StoreFull, StoreNoMemory,
	StoreCannotSave, StoreReplicaCut, StoreBlocksPublish,
	StoreFewReplicas, StoreNoLeader}

// changed records the states that began, ended or were last recorded a
// while ago.
func (r *StoreRound) changed(
	pod inventory.EntityID, states map[StoreClass]string,
) []inventory.Observation {
	now := r.cfg.Now()
	var out []inventory.Observation
	for _, class := range storeClasses {
		key, says := storeKey{pod, class}, states[class]
		had := r.known[key]
		if had == nil {
			had = &standingState{}
			r.known[key] = had
		}
		if says == "" {
			had.clear = now
		}
		if says == had.says &&
			(says == "" || now.Sub(had.noted) < storeRepeat) {
			continue
		}
		had.says, had.noted = says, now
		out = append(out, StoreStateNote(pod, StoreState{
			Class: class, Says: says, Clear: had.clear}, now))
	}
	return out
}

// storeTargets lists the running stores whose numbers a pod serves,
// sorted and bounded.
func storeTargets(model inventory.Reader) []storeTarget {
	images := map[inventory.EntityID][]string{}
	for _, c := range model.Entities(KindContainer) {
		pod, _, _ := strings.Cut(c.Name, "/")
		image, _ := model.Attribute(c, AttrImage)
		id := inventory.CoreID(KindPod, c.Namespace, pod)
		images[id] = append(images[id], imageBase(image.Value.AsText()))
	}
	var out []storeTarget
	for page, of := range images {
		for _, product := range storeProducts {
			if !slices.ContainsFunc(of, func(image string) bool {
				return slices.Contains(product.images, image)
			}) {
				continue
			}
			store, ok := page, true
			if !product.own && len(of) == 1 {
				store, ok = exportedStore(model, page, product.cluster)
			}
			if ok {
				out = append(out, storeTarget{store, page, product})
			}
			break
		}
	}
	sort.Slice(out, func(a, b int) bool {
		return out[a].page.String() < out[b].page.String()
	})
	return out[:min(len(out), maxStorePods)]
}

// storeExporter reports an image that only serves a store's numbers.
func storeExporter(image string) bool {
	return slices.ContainsFunc(storeProducts, func(p storeProduct) bool {
		return !p.own && slices.Contains(p.images, imageBase(image))
	})
}

// imageBase is an image's name without registry, tag and digest.
func imageBase(image string) string {
	image, _, _ = strings.Cut(image, "@")
	name, _, _ := strings.Cut(path.Base(image), ":")
	return name
}

// exportedStore is the one pod behind the one Service an exporter that
// runs alone is configured to call. With several, its numbers could be
// of any, unless they are the whole cluster's.
func exportedStore(
	model inventory.Reader, exporter inventory.EntityID, cluster bool,
) (inventory.EntityID, bool) {
	entity, _ := model.Entity(exporter)
	calls := ServiceCalls(entity)
	if len(calls) != 1 {
		return inventory.EntityID{}, false
	}
	var pods []inventory.EntityID
	for _, link := range Links(model, calls[0].Service) {
		if link.Type == inventory.Selects && link.To.Kind == KindPod {
			pods = append(pods, link.To)
		}
	}
	if len(pods) == 0 || len(pods) > 1 && !cluster {
		return inventory.EntityID{}, false
	}
	sort.Slice(pods, func(a, b int) bool {
		return inventory.CompareIDs(pods[a], pods[b]) < 0
	})
	return pods[0], true
}

// readPodPage reads a pod's metrics page, where its scrape annotations
// say or else at port and path.
func readPodPage(
	ctx context.Context, model inventory.Reader, pages PageSource,
	pod inventory.EntityID, port, path string,
) ([]byte, bool) {
	ip, _ := model.Attribute(pod, AttrPodIP)
	scheme := "http"
	scrape, _ := model.Attribute(pod, AttrScrape)
	if s, p, at, ok := ScrapeTarget(scrape.Value.AsText()); ok {
		scheme, port, path = s, p, at
	}
	return pages.Read(ctx, scheme, ip.Value.AsText(), port, path)
}
