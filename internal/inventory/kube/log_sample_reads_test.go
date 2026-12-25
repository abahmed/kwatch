package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every workload has its turn within a few minutes, up to the size where
// the bound on calls to the API server takes over.
func TestReadsForGrowsWithTheCluster(t *testing.T) {
	for n, want := range map[int]int{1: 6, 48: 6, 90: 12, 300: 38,
		5000: 40} {
		assert.Equal(t, want, readsFor(n), n)
	}
}
