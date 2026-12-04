package incident

import (
	"slices"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// One object, one story. A crash loop words its failure differently at
// each look: an init container waits, exits with an error, waits out its
// back-off, and its pod stays Pending. While the container waits, the
// Service it waits for explains it; between two waits nothing does, and
// a finding the pod had not raised before would open an incident of its
// own beside the one people were told about, saying no outside cause
// was found. A failure with no outside cause, of a pod whose failures
// are told in the incident of another root that still fails, joins that
// incident: nothing about the cause changed, only the words. So does a
// Service with no outside cause whose workload's failure is told: its
// empty endpoints are that failure.

// toldPod is the incident a failing pod was told in and when.
type toldPod struct {
	id string
	at time.Time
}

// retakeReworded sends a failure with no outside cause to the announced
// incident of another root where its pod's failures are told, while
// that root still fails.
func (m *Manager) retakeReworded(
	now time.Time, s detection.Finding, where placement,
) placement {
	if m.model == nil || s.Advisory || !m.noOutsideCause(s, where) {
		return where
	}
	p := m.storyOf(now, s)
	if p == nil || p.Root == where.root || !m.rootFails(p) {
		return where
	}
	return m.stayWith(p, where)
}

// storyOf is the live incident of another root that tells the failures
// of s's object: its pod's, or, for a Service with no ready endpoints,
// the workload's whose pods it selects.
func (m *Manager) storyOf(now time.Time, s detection.Finding) *Incident {
	id := s.Entity
	if pod, ok := rootcause.PodOf(m.model, id); ok {
		return m.podToldIn(now, pod)
	}
	if id.Kind != kube.KindService ||
		!s.Mode.Within(detection.ModeNoEndpoints) {
		return nil
	}
	var found *Incident
	for _, p := range m.incidents {
		if p.State != Resolved && wasAnnounced(p) &&
			m.servesFor(id, p.Root) && (found == nil || p.ID < found.ID) {
			found = p
		}
	}
	return found
}

// noOutsideCause reports a placement that names no cause outside the
// failure's own workload: none at all, or its workload breaking on its
// own.
func (m *Manager) noOutsideCause(s detection.Finding, where placement) bool {
	if where.cause == nil {
		return true
	}
	return where.cause.Rule == selfRow && m.model != nil &&
		(sameChain(m.model, where.root, s.Entity) ||
			m.servesFor(s.Entity, where.root))
}

// servesFor reports a Service that selects the pods of workload: it
// is part of the workload's story even with no endpoint left.
func (m *Manager) servesFor(service, workload inventory.EntityID) bool {
	if service.Kind != kube.KindService {
		return false
	}
	w, ok := m.model.Entity(workload)
	return ok && slices.Contains(kube.ServicesSelecting(m.model, w), service)
}

// podToldIn is the live incident of another root that tells a failure
// of pod: one of its members, or one that left it moments ago while the
// pod still failed (noteReworded).
func (m *Manager) podToldIn(now time.Time, pod inventory.EntityID) *Incident {
	if told, ok := m.reworded[pod]; ok {
		p := m.incidents[told.id]
		if p != nil && p.State != Resolved &&
			now.Sub(told.at) <= RepageWindow {
			return p
		}
		delete(m.reworded, pod)
	}
	var found *Incident
	for _, p := range m.incidents {
		if p.State != Resolved && m.toldOutside(p, pod) &&
			(found == nil || p.ID < found.ID) {
			found = p
		}
	}
	return found
}

// toldOutside reports an announced incident that holds a failure of pod
// although it is rooted at another workload.
func (m *Manager) toldOutside(p *Incident, pod inventory.EntityID) bool {
	if !wasAnnounced(p) || !IsWorkload(p.Root.Kind) ||
		defaultRoot(m.model, pod) == p.Root {
		return false
	}
	for key, s := range p.Members {
		if s.Advisory || s.Severity <= detection.Info {
			continue
		}
		if of, ok := rootcause.PodOf(m.model, key.Entity); ok && of == pod {
			return true
		}
	}
	return false
}

// noteReworded remembers the incident a failure of a pod left while the
// pod still fails in another way, when that incident is rooted outside
// the pod's workload: the next words of the failure go back to it.
func (m *Manager) noteReworded(
	now time.Time, p *Incident, s detection.Finding,
) {
	if m.model == nil || s.Advisory || !wasAnnounced(p) {
		return
	}
	pod, ok := rootcause.PodOf(m.model, s.Entity)
	if !ok || !IsWorkload(p.Root.Kind) || defaultRoot(m.model, pod) == p.Root {
		return
	}
	for other, told := range m.reworded {
		if now.Sub(told.at) > RepageWindow {
			delete(m.reworded, other)
		}
	}
	if m.reworded == nil {
		m.reworded = map[inventory.EntityID]toldPod{}
	}
	m.reworded[pod] = toldPod{id: p.ID, at: now}
}

// podStillDown reports a member whose pod is still there and not
// ready: a container of a crash loop that runs again between two
// failures, or a pod that waits for its init containers, has not
// recovered, though the finding that said how it failed has ended.
func (m *Manager) podStillDown(id inventory.EntityID) bool {
	if m.model == nil {
		return false
	}
	pod, ok := rootcause.PodOf(m.model, id)
	if !ok {
		return false
	}
	e, ok := m.model.Entity(pod)
	if !ok {
		return false
	}
	ready, known := boolAttr(e, kube.AttrReady)
	return known && !ready
}
