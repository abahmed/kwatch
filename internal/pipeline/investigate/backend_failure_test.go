package investigate

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBackendFailureIsSaidOncePerKind(t *testing.T) {
	backendFailed.Delete("probe")
	noteBackendFailure("probe", nil)
	noteBackendFailure("probe", context.Canceled)
	_, said := backendFailed.Load("probe")
	assert.False(t, said, "no error and a cancelled read say nothing")
	noteBackendFailure("probe", errors.New("boom"))
	_, said = backendFailed.Load("probe")
	assert.True(t, said)
	noteBackendFailure("probe", errors.New("boom"))
	backendFailed.Delete("probe")
}
