package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCleanLogLinesFollowsTheContainerLogRules(t *testing.T) {
	var in []string
	for i := 0; i < logTailLines+50; i++ {
		in = append(in, "line "+strings.Repeat("x", 3))
	}
	in = append(in, "", "db password=hunter2hunter2hunter2 failed")

	got := CleanLogLines(in)

	assert.Len(t, got, logTailLines, "only the last lines are kept")
	last := got[len(got)-1]
	assert.NotContains(t, last, "hunter2")
	assert.Contains(t, last, "failed")
}
