package dashboard

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/redact"
)

func TestDashboardFieldsUseEntropyRedaction(t *testing.T) {
	p := leftoverIssue()
	p.Problem = "login failed for a8Xk29sLpQ0zVn47RtYh1BcDe3FgHj56"
	got := toListItem(p).Title
	assert.NotContains(t, got, "a8Xk29sLpQ0zVn47RtYh1BcDe3FgHj56")
	assert.Equal(t, got, redact.Evidence(got))
}
