package app

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The installer computes the same ID in bash and registers the cluster
// under it. kwatch.dev tests this same pair: change neither side alone.
func TestClusterIDFromUIDMatchesTheInstallerVector(t *testing.T) {
	require.Equal(t, "67865b22-4bda-49aa-ba6f-1f73c6353bfa",
		clusterIDFromUID("3f2b8c1e-7d4a-4e59-9b06-5a1c2d3e4f50"))
}
