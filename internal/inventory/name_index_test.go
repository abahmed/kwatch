package inventory

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// generated stands for redaction's choice: names that look random.
func generated(name string) bool { return strings.HasPrefix(name, "csi-") }

// The model knows the names it indexes while it holds their records,
// tombstones included, and forgets them with the last record.
func TestModelKnowsTheNamesItIndexes(t *testing.T) {
	m := NewModel(Options{IndexName: generated})
	at := time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC)
	attach := CoreID("volumeattachment", "", "csi-0520220e0f12bb84")
	pod := CoreID("pod", "shop", "csi-like")
	twin := CoreID("pod", "shop", attach.Name)
	for _, id := range []EntityID{attach, pod, twin} {
		_, err := m.Apply(Observation{Kind: Observed, Source: "k8s",
			At: at, Entity: id})
		assert.NoError(t, err)
	}
	assert.True(t, m.KnowsName(attach.Name))
	assert.True(t, m.KnowsName(pod.Name), "the index picks by name")
	assert.False(t, m.KnowsName("csi-unknown"))

	for _, id := range []EntityID{attach, twin} {
		_, _ = m.Apply(Observation{Kind: Gone, Source: "k8s",
			At: at.Add(time.Second), Entity: id})
	}
	assert.True(t, m.KnowsName(attach.Name), "a tombstone is known")

	m.Prune(at.Add(time.Hour))
	assert.False(t, m.KnowsName(attach.Name))
	assert.True(t, m.KnowsName(pod.Name))
}

func TestModelWithoutAnIndexKnowsNoName(t *testing.T) {
	m := NewModel(Options{})
	id := CoreID("volumeattachment", "", "csi-0520220e0f12bb84")
	_, _ = m.Apply(Observation{Kind: Observed, Source: "k8s",
		At: time.Date(2025, 6, 15, 10, 0, 0, 0, time.UTC), Entity: id})

	assert.False(t, m.KnowsName(id.Name))
}
