package explain

import (
	"slices"
	"sort"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A controller whose pods all fail alike can leave thousands of them: a
// kubelet that rejects a pod marks it Failed, and the ReplicaSet makes
// the next one at once. Each says what the others say, so solving every
// one would cost minutes and add nothing. The failures of one
// controller on one node with the same findings and the same error text
// are a crowd: crowdLeaders of them are solved, and the others follow,
// taking the explanation their leaders got. Followers stay in the
// snapshot's findings, so nothing counts them as healthy.

// crowdLeaders is how many failures of a crowd are solved. The oldest
// are taken, so a pod that joins later changes nothing solved.
const crowdLeaders = MaxFanIn

// crowd maps each follower to a leader of its crowd.
type crowd map[inventory.EntityID]inventory.EntityID

// crowdsOf finds the followers among failing.
func crowdsOf(s Snapshot, failing []inventory.EntityID) crowd {
	if len(failing) <= crowdLeaders {
		return nil
	}
	alike := map[string][]inventory.EntityID{}
	v := &view{s: s}
	for _, id := range failing {
		if key, ok := v.crowdKey(id); ok {
			alike[key] = append(alike[key], id)
		}
	}
	out := crowd{}
	for _, ids := range alike {
		if len(ids) <= crowdLeaders {
			continue
		}
		began := make(map[inventory.EntityID]timeValue, len(ids))
		for _, id := range ids {
			began[id] = v.earliestSince([]inventory.EntityID{id})
		}
		sort.SliceStable(ids, func(i, j int) bool {
			return began[ids[i]].t.Before(began[ids[j]].t)
		})
		for _, id := range ids[crowdLeaders:] {
			out[id] = ids[0]
		}
	}
	return out
}

// crowdKey tells failures of one crowd apart from others: the pod's
// controller and node, the container's name, and what its findings and
// logs say with the parts that differ between replicas taken out. Only
// a pod with a controller, or a container of one, is in a crowd.
func (v *view) crowdKey(id inventory.EntityID) (string, bool) {
	pod, ok := v.podOf(id)
	if !ok {
		return "", false
	}
	owner, ok := inventory.Owner(v.s.Model, pod)
	if !ok {
		return "", false
	}
	parts := []string{string(id.Kind), owner.String()}
	if id.Kind == kube.KindContainer {
		parts = append(parts, strings.TrimPrefix(id.Name, pod.Name))
	}
	for _, node := range v.s.Model.Related(pod, inventory.RunsOn,
		inventory.Outgoing) {
		parts = append(parts, node.Name)
	}
	var said []string
	for _, f := range v.s.Findings[id] {
		said = append(said, findingKey(f))
	}
	for _, line := range v.rawLogLines(id) {
		said = append(said, format.Signature(line))
	}
	slices.Sort(said)
	return strings.Join(append(parts, said...), "\x00"), true
}

// findingKey is what a finding says, the same for every replica that
// fails in the same way.
func findingKey(f detection.Finding) string {
	parts := []string{f.Reason, string(f.Mode)}
	if f.Advisory {
		parts = append(parts, "advisory")
	}
	for _, e := range f.Evidence {
		if e.Label == detection.EvidenceError {
			parts = append(parts, format.Signature(e.Value))
		}
	}
	return strings.Join(parts, "\x01")
}

// without drops the followers from ids.
func (c crowd) without(ids []inventory.EntityID) []inventory.EntityID {
	if len(c) == 0 {
		return ids
	}
	out := make([]inventory.EntityID, 0, len(ids))
	for _, id := range ids {
		if _, follows := c[id]; !follows {
			out = append(out, id)
		}
	}
	return out
}

// followed is the crowds the areas a Solve returns must tell about.
type followed struct {
	// of lists the followers of a leader, sorted.
	of map[inventory.EntityID][]inventory.EntityID
	// moved are the followers that are new or changed: they need a
	// place even when their leader's area is not solved again.
	moved map[inventory.EntityID]bool
}

// followedBy indexes c; before is the crowd of the last Solve.
func (c crowd) followedBy(
	before crowd, dirty map[inventory.EntityID]bool,
) followed {
	out := followed{of: map[inventory.EntityID][]inventory.EntityID{},
		moved: map[inventory.EntityID]bool{}}
	for _, id := range sortedKeys(c) {
		leader := c[id]
		out.of[leader] = append(out.of[leader], id)
		if before[id] != leader || dirty[id] {
			out.moved[id] = true
		}
	}
	return out
}

// widen is area with the followers of its failures, each explained as
// its leader is.
func (f followed) widen(area Area) Area {
	if len(f.of) == 0 || !f.leads(area.Failures) {
		return area
	}
	area.Failures = f.join(area.Failures)
	area.Unexplained = f.join(area.Unexplained)
	area.Withheld = f.join(area.Withheld)
	area.ChangeRefuted = f.join(area.ChangeRefuted)
	area.Causes = f.joinCauses(area.Causes)
	area.Held = f.joinCauses(area.Held)
	area.Trace.Checked = joinNotes(f, area.Trace.Checked)
	area.Trace.Compared = joinNotes(f, area.Trace.Compared)
	return area
}

// movedOf is the widened area narrowed to its moved followers, and
// whether it has any.
func (f followed) movedOf(area Area) (Area, bool) {
	if len(f.moved) == 0 || !f.leads(area.Failures) {
		return Area{}, false
	}
	wide := f.widen(area)
	var failures []inventory.EntityID
	for _, id := range wide.Failures {
		if f.moved[id] {
			failures = append(failures, id)
		}
	}
	// Only a solve that places every failure can refute a change.
	wide.Failures, wide.ChangeRefuted = failures, nil
	return wide, len(failures) > 0
}

// leads reports a leader among ids.
func (f followed) leads(ids []inventory.EntityID) bool {
	return slices.ContainsFunc(ids, func(id inventory.EntityID) bool {
		return len(f.of[id]) > 0
	})
}

// join is ids with the followers of each, sorted.
func (f followed) join(ids []inventory.EntityID) []inventory.EntityID {
	if !f.leads(ids) {
		return ids
	}
	out := slices.Clone(ids)
	for _, id := range ids {
		out = append(out, f.of[id]...)
	}
	sortIDs(out)
	return out
}

func (f followed) joinCauses(causes []Cause) []Cause {
	out := slices.Clone(causes)
	for i := range out {
		out[i].Covers = f.join(out[i].Covers)
	}
	return out
}

// joinNotes gives each follower the notes of its leader.
func joinNotes[T any](
	f followed, notes map[inventory.EntityID][]T,
) map[inventory.EntityID][]T {
	out := make(map[inventory.EntityID][]T, len(notes))
	for id, note := range notes {
		out[id] = note
		for _, follower := range f.of[id] {
			out[follower] = note
		}
	}
	return out
}
