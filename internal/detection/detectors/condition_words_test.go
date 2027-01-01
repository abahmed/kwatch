package detectors

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A condition without a reason leaves no empty parentheses: the resize
// controller sets ControllerResizeError with a message and no reason.
func TestConditionSummaryWithoutAReasonHasNoEmptyParentheses(
	t *testing.T,
) {
	resize := resizeErrorCheck("ControllerResizeError")

	assert.Equal(t, "Volume resize failed", resize.words(""))
	assert.Equal(t, "Volume resize failed (Boom)", resize.words("Boom"))
	assert.Equal(t, "Volume modification failed",
		volumeModifyCheck().words(""))
	assert.Equal(t, "Controller cannot create pods",
		replicaFailureCheck("ReplicaFailure").words(""))
}
