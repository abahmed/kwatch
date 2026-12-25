package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

func TestTheLivenessProbeWithTheWrongPortIsNamed(t *testing.T) {
	cause := &rootcause.CauseRecord{Rule: explain.RuleProbePortMismatch,
		Place: &detection.Place{Path: "livenessProbe.grpc.port"}}
	assert.Equal(t, "its liveness probe checks a port the container does "+
		"not listen on", tableWordsFor(cause))
	cause.Place.Path = "readinessProbe.httpGet.port"
	assert.Equal(t, "its probe checks a port the container does not "+
		"listen on", tableWordsFor(cause))
}
