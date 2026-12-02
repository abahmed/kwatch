package incident

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// lastNote is the latest timeline note of p.
func lastNote(p Incident) string {
	if len(p.Timeline) == 0 {
		return ""
	}
	return p.Timeline[len(p.Timeline)-1].Text
}

// The last failure of an announced incident becomes its own root, which
// has an announced incident already. The incident closes into it, and
// its timeline says where its failures went: revise names no new cause
// when the failure explains itself.
func TestSupersedeOfAFailureThatBecameItsOwnRootIsNoted(t *testing.T) {
	r := newRig(t, Config{})
	node := entity(kube.KindNode, "n1")
	api := podSig("api")
	old := &Incident{ID: "old", Root: node, State: Open,
		Announced: at(0), Members: map[detection.Key]detection.Finding{}}
	target := &Incident{ID: "target", Root: api.Entity, State: Open,
		Announced: at(0), Members: map[detection.Key]detection.Finding{
			api.Key(): api}}
	r.m.incidents[old.ID], r.m.incidents[target.ID] = old, target
	r.m.index(old)
	r.m.index(target)

	moved := r.m.moveEmpty(at(time.Minute), old, api.Entity, api.Entity)

	require.False(t, moved)
	require.Equal(t, "target", old.SupersededBy)
	assert.Equal(t, "cause revised: its failures moved to pod shop/api",
		lastNote(*old))
}

// A move into an incident that ended first is cancelled, and the
// timeline says so: the incident goes on by itself.
func TestCancelledSupersedeIsNoted(t *testing.T) {
	r := newRig(t, Config{})
	node := entity(kube.KindNode, "n1")
	api, serviceA := podSig("api"), podSig("service-a")
	r.cause(api.Entity, node, "node down")
	r.raise(at(0), api, serviceA)
	require.Len(t, r.tick(at(DefaultSettle)), 2)
	r.cause(serviceA.Entity, node, "node down")
	r.apply(at(2*time.Minute), detection.Changed, serviceA)
	r.m.mu.Lock()
	r.m.lookup(node).State = Resolved
	r.m.mu.Unlock()

	r.tick(at(2*time.Minute + time.Second))

	p := r.of(serviceA.Entity)
	require.Empty(t, p.SupersededBy)
	assert.True(t, strings.HasPrefix(lastNote(p), "move cancelled: "),
		"got %q", lastNote(p))
}
