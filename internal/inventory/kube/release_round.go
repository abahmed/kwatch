package kube

import (
	"context"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// releaseRoundEvery is how often the versions are measured: as often as
// the kubelet statistics it reads are refreshed.
const releaseRoundEvery = time.Minute

// ReleaseRoundConfig configures the release round.
type ReleaseRoundConfig struct {
	Model  inventory.Reader
	Now    func() time.Time
	Submit Submit
}

// ReleaseRound keeps, for each workload, what its pods measured on the
// version it runs and on the version before, and writes both beside each
// other on the workload. It reads only what the model already holds, so
// it costs no request. Pods that are not ready are left out: a pod that
// starts or fails uses memory in its own way. The history is in memory;
// after a restart of kwatch there is no comparison until the next
// release.
type ReleaseRound struct {
	cfg     ReleaseRoundConfig
	history map[inventory.EntityID]*releaseHistory
}

// NewReleaseRound builds the round.
func NewReleaseRound(cfg ReleaseRoundConfig) *ReleaseRound {
	return &ReleaseRound{cfg: cfg,
		history: map[inventory.EntityID]*releaseHistory{}}
}

// Run measures every releaseRoundEvery until ctx ends.
func (r *ReleaseRound) Run(ctx context.Context) {
	ticker := time.NewTicker(releaseRoundEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.Round(ctx)
		}
	}
}

// Round measures every workload once.
func (r *ReleaseRound) Round(ctx context.Context) {
	now := r.cfg.Now()
	live := map[inventory.EntityID]bool{}
	var out []inventory.Observation
	for _, kind := range []inventory.Kind{
		KindDeployment, KindStatefulSet, KindDaemonSet} {
		for _, w := range r.cfg.Model.Entities(kind) {
			live[w] = true
			if o, changed := r.measure(w, now); changed {
				out = append(out, o)
			}
		}
	}
	maps.DeleteFunc(r.history,
		func(id inventory.EntityID, _ *releaseHistory) bool {
			return !live[id]
		})
	if len(out) > 0 {
		r.cfg.Submit(ctx, out...)
	}
}

// measure adds one reading per version of w and returns the comparison
// when it is not the one told last.
func (r *ReleaseRound) measure(
	w inventory.EntityID, now time.Time,
) (inventory.Observation, bool) {
	newest, ok := r.newestVersion(w)
	if !ok {
		return inventory.Observation{}, false
	}
	h := r.history[w]
	if h == nil {
		h = &releaseHistory{}
		r.history[w] = h
	}
	r.addUsage(h, w, newest, now)
	r.addErrors(h, w)
	attrs := h.attributes(now)
	if maps.EqualFunc(attrs, h.told, inventory.Value.Equal) {
		return inventory.Observation{}, false
	}
	h.told = attrs
	return inventory.Observation{Kind: inventory.Observed,
		Source: releaseSource, At: now, Entity: w, Attributes: attrs}, true
}

// addUsage adds the mean of this round over the ready pods of each
// version. The newest version counts from its first ready pod.
func (r *ReleaseRound) addUsage(
	h *releaseHistory, w inventory.EntityID, newest string, now time.Time,
) {
	pods := map[string][]inventory.EntityID{}
	for _, pod := range OwnedPods(r.cfg.Model, w) {
		if version := r.versionOf(pod, w); version != "" &&
			podServes(r.cfg.Model, pod) {
			pods[version] = append(pods[version], pod)
		}
	}
	if len(pods[newest]) > 0 {
		h.switchTo(newest, now)
	}
	for version, of := range pods {
		v := h.of(version)
		if v == nil {
			continue
		}
		if mean, ok := r.meanOf(of, now, AttrMemoryWorking, true); ok {
			v.measures[measureMemory].add(mean)
		}
		if mean, ok := r.meanOf(of, now, AttrThrottledPct, false); ok {
			v.measures[measureThrottled].add(mean)
		}
	}
}

// addErrors counts a log sample once, for the version of the pod it was
// read from.
func (r *ReleaseRound) addErrors(h *releaseHistory, w inventory.EntityID) {
	pod, ok := r.cfg.Model.Attribute(w, AttrLogPod)
	if !ok || !pod.Updated.After(h.errorsAt) {
		return
	}
	h.errorsAt = pod.Updated
	errs, ok := r.number(w, AttrLogErrors)
	seconds, known := r.number(w, AttrLogWindow)
	if !ok || !known || seconds <= 0 {
		return
	}
	version := r.versionOf(
		inventory.CoreID(KindPod, w.Namespace, pod.Value.AsText()), w)
	if v := h.of(version); version != "" && v != nil {
		v.measures[measureErrors].add(errs * 60 / seconds)
	}
}

// meanOf is the mean of attr over the pods read since the last round.
// The containers of a pod are summed, or else the highest one counts.
func (r *ReleaseRound) meanOf(
	pods []inventory.EntityID, now time.Time, attr string, sum bool,
) (float64, bool) {
	total, read := 0.0, 0
	for _, pod := range pods {
		value, ok := 0.0, false
		for _, c := range r.cfg.Model.Related(pod, inventory.OwnedBy,
			inventory.Incoming) {
			a, has := r.cfg.Model.Attribute(c, attr)
			n, number := a.Value.AsNumber()
			if c.Kind != KindContainer || !has || !number ||
				now.Sub(a.Updated) > 2*releaseRoundEvery {
				continue
			}
			ok = true
			if sum {
				value += n
			} else {
				value = max(value, n)
			}
		}
		if ok {
			total, read = total+value, read+1
		}
	}
	return total / float64(max(read, 1)), read > 0
}

func (r *ReleaseRound) number(
	id inventory.EntityID, attr string,
) (float64, bool) {
	a, ok := r.cfg.Model.Attribute(id, attr)
	if !ok {
		return 0, false
	}
	return a.Value.AsNumber()
}

// newestVersion is the name of the ReplicaSet or ControllerRevision of w
// with the highest revision number.
func (r *ReleaseRound) newestVersion(w inventory.EntityID) (string, bool) {
	name, best := "", 0
	for _, id := range r.cfg.Model.Related(w, inventory.OwnedBy,
		inventory.Incoming) {
		if id.Kind != KindReplicaSet && id.Kind != KindControllerRevision {
			continue
		}
		a, _ := r.cfg.Model.Attribute(id, AttrRevision)
		n, err := strconv.Atoi(a.Value.AsText())
		if err == nil && n > best {
			name, best = id.Name, n
		}
	}
	return name, best > 0
}

// versionOf names the ReplicaSet or ControllerRevision pod was made
// from; "" when it is not known.
func (r *ReleaseRound) versionOf(pod, w inventory.EntityID) string {
	if w.Kind == KindDeployment {
		for _, id := range r.cfg.Model.Related(pod, inventory.OwnedBy,
			inventory.Outgoing) {
			if id.Kind == KindReplicaSet {
				return id.Name
			}
		}
		return ""
	}
	hash := PodRevisionHash(r.cfg.Model, pod)
	if hash == "" || strings.HasPrefix(hash, w.Name+"-") {
		return hash
	}
	return w.Name + "-" + hash
}

// podServes reports a pod that is Running and Ready.
func podServes(model inventory.Reader, pod inventory.EntityID) bool {
	phase, _ := model.Attribute(pod, AttrPhase)
	ready, _ := model.Attribute(pod, AttrReady)
	isReady, _ := ready.Value.AsBool()
	return phase.Value.AsText() == "Running" && isReady
}
