package kube

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestMissingEnvNameReadsTheVariableAStartErrorNames(t *testing.T) {
	for line, want := range map[string]string{
		"Error: required environment variable STRIPE_KEY is not set": "STRIPE_KEY",
		"missing required env var: DATABASE_URL":                     "DATABASE_URL",
		"FATAL: API_TOKEN is required":                               "API_TOKEN",
		"environment variable `REDIS_ADDR` not defined":              "REDIS_ADDR",
		"the config file is missing":                                 "",
		"environment variable foo is not set":                        "",
		"x509: TLS is required":                                      "",
		"SSL is required for this connection":                        "",
	} {
		assert.Equal(t, want, MissingEnvName(line), line)
	}
}

func TestSetTemplateEnvMarksACutListAsUnknown(t *testing.T) {
	var env []corev1.EnvVar
	for i := range maxTemplateEnv + 5 {
		env = append(env, corev1.EnvVar{Name: fmt.Sprintf("VAR_%03d", i)})
	}
	template := &corev1.PodTemplateSpec{Spec: corev1.PodSpec{
		Containers: []corev1.Container{{Env: env}}}}
	attrs := map[string]inventory.Value{}
	setTemplateEnv(attrs, template)
	fields := strings.Fields(attrs[AttrTemplateEnv].AsText())
	assert.Equal(t, EnvFromMark, fields[len(fields)-1])
}
