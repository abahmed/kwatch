package app

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// staleSource answers Current as a source whose pod watch stopped
// getting through does, while Verifiable-style reads would say yes.
type staleSource struct{ stale inventory.Kind }

func (s staleSource) Current(kind inventory.Kind) bool {
	return kind != s.stale
}

func (s staleSource) CurrentObject(id inventory.EntityID) bool {
	return id.Kind != s.stale
}

func TestIncidentConfigReadsCurrentNotVerifiable(t *testing.T) {
	pod := inventory.CoreID(kube.KindPod, "shop", "api")
	assert.True(t, observableKind(nil, kube.KindPod), "no source yet")
	assert.True(t, observableObject(nil, pod))

	src := staleSource{stale: kube.KindPod}
	assert.False(t, observableKind(src, kube.KindPod))
	assert.True(t, observableKind(src, kube.KindNode))
	assert.False(t, observableObject(src, pod))
}

func TestPipelineBuildHasNoCurrentSourceBeforeTheSourceExists(t *testing.T) {
	p := &pipelineBuild{}
	assert.Nil(t, p.currentSource())
}
