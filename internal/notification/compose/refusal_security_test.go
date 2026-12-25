package compose

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPodSecurityRefusalKeepsTheRefusedSettings(t *testing.T) {
	said := `"restricted:latest": allowPrivilegeEscalation != false ` +
		`(container "app" must set securityContext.x=false), ` +
		`runAsNonRoot != true (pod or container "app" must set secu`
	assert.Equal(t, `"restricted:latest": allowPrivilegeEscalation != `+
		`false, runAsNonRoot != true`,
		perContainer.ReplaceAllString(said, ""))
}
