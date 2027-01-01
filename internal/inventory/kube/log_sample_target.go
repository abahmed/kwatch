package kube

import (
	"sort"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// sampleTarget picks the container to read: the first container of a
// pod of w that is Running and Ready (samplePod).
func (r *LogSampleRound) sampleTarget(
	w inventory.EntityID,
) (inventory.EntityID, bool) {
	var ready []inventory.EntityID
	for _, pod := range OwnedPods(r.cfg.Model, w) {
		if r.runningReady(pod) {
			ready = append(ready, pod)
		}
	}
	if len(ready) == 0 {
		return inventory.EntityID{}, false
	}
	sort.Slice(ready, func(a, b int) bool {
		return ready[a].Name < ready[b].Name
	})
	return r.containerOf(r.samplePod(w, ready))
}

// samplePod is the pod of w to read among the ready ones, sorted. The
// pod whose last window showed a burst or a failing call is read again:
// a sibling's clean window would end its run and stop the burst, and the
// failure would flap with every turn. Else a newcomer is read, else the
// pods take turns. The turn counts the windows read, and outlasts the
// history (windowCount.turn).
func (r *LogSampleRound) samplePod(
	w inventory.EntityID, ready []inventory.EntityID,
) inventory.EntityID {
	windows := r.history[w]
	turn := 0
	if n := len(windows); n > 0 {
		last := windows[n-1]
		if last.burst || last.callFailure != "" {
			for _, pod := range ready {
				if pod.Name == last.pod {
					return pod
				}
			}
		}
		turn = last.turn + 1
	}
	if newest, ok := r.newcomer(ready); ok {
		return newest
	}
	return ready[turn%len(ready)]
}

// containerOf is the first container of pod by name. Its containers are
// found through their relation to it, not by listing every container.
func (r *LogSampleRound) containerOf(
	pod inventory.EntityID,
) (inventory.EntityID, bool) {
	for _, c := range r.cfg.Model.Related(pod, inventory.PartOf,
		inventory.Incoming) {
		if c.Kind == KindContainer {
			return c, true
		}
	}
	// A container observed before its relation.
	for _, c := range r.cfg.Model.EntitiesIn(KindContainer, pod.Namespace) {
		if strings.HasPrefix(c.Name, pod.Name+"/") {
			return c, true
		}
	}
	return inventory.EntityID{}, false
}

// newcomerAge is how long a pod started after its siblings is the one
// read, and newcomerGap by how much later it must have started.
const (
	newcomerAge = 30 * time.Minute
	newcomerGap = 2 * time.Minute
)

// newcomer is the one pod that started well after every other pod of
// its workload, a short while ago. It may have read a newer config or
// landed on another node: what broke since shows in its log first, and
// rotating would mix it with its siblings' clean windows.
func (r *LogSampleRound) newcomer(
	pods []inventory.EntityID,
) (inventory.EntityID, bool) {
	var newest inventory.EntityID
	var at, before time.Time
	for _, pod := range pods {
		created, ok := r.cfg.Model.Attribute(pod, AttrCreated)
		if !ok {
			return newest, false
		}
		switch t := created.Value.AsTime(); {
		case t.After(at):
			newest, at, before = pod, t, at
		case t.After(before):
			before = t
		}
	}
	return newest, !before.IsZero() && at.Sub(before) >= newcomerGap &&
		r.cfg.Now().Sub(at) <= newcomerAge
}

func (r *LogSampleRound) runningReady(pod inventory.EntityID) bool {
	e, ok := r.cfg.Model.Entity(pod)
	if !ok {
		return false
	}
	phase, _ := e.Attribute(AttrPhase)
	ready, _ := e.Attribute(AttrReady)
	isReady, _ := ready.Value.AsBool()
	return phase.Value.AsText() == "Running" && isReady
}
