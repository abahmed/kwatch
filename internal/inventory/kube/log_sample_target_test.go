package kube_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// clusterScans counts the lists of every entity of one kind.
type clusterScans struct {
	inventory.Reader
	containers int
}

func (c *clusterScans) Entities(kind inventory.Kind) []inventory.EntityID {
	if kind == kube.KindContainer {
		c.containers++
	}
	return c.Reader.Entities(kind)
}

// The container of a sampled pod is found without listing every
// container of the cluster: that list is sorted under the model's lock,
// once per workload read.
func TestLogSampleRoundFindsContainersWithoutAClusterScan(t *testing.T) {
	h := newSampleHarness(t)
	for i := range 10 {
		h.workload(fmt.Sprintf("w%02d", i), true)
	}
	scans := &clusterScans{Reader: h.model}
	round := kube.NewLogSampleRound(kube.LogSampleConfig{
		Logs: h.reader, Model: scans, Now: func() time.Time { return h.now },
		Submit: func(context.Context, ...inventory.Observation) {}})

	round.Round(context.Background())

	assert.Len(t, h.reader.reads, 6)
	assert.Equal(t, "shop", h.reader.reads[0].Namespace)
	assert.Equal(t, "w00-0/app", h.reader.reads[0].Name)
	assert.Zero(t, scans.containers)
}
