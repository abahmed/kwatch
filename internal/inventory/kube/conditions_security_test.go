package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestEventTextKeepsEverySettingPodSecurityRefuses(t *testing.T) {
	advice := `(container "auth-app" must set securityContext.` +
		`allowPrivilegeEscalation=false or drop capabilities ["ALL"])`
	got := eventText(`Error creating: pods "a" is forbidden: violates ` +
		`PodSecurity "restricted:latest": allowPrivilegeEscalation != ` +
		`false ` + advice + `, unrestricted capabilities ` + advice +
		`, runAsNonRoot != true ` + advice + `, seccompProfile ` + advice)
	assert.Equal(t, `Error creating: pods "a" is forbidden: violates `+
		`PodSecurity "restricted:latest": allowPrivilegeEscalation != `+
		`false, unrestricted capabilities, runAsNonRoot != true, `+
		`seccompProfile`, got)
}
