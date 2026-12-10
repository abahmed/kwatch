package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMissingEnvNameReadsTheVariableAStartErrorNames(t *testing.T) {
	for line, want := range map[string]string{
		"Error: required environment variable STRIPE_KEY is not set": "STRIPE_KEY",
		"missing required env var: DATABASE_URL":                     "DATABASE_URL",
		"FATAL: API_TOKEN is required":                               "API_TOKEN",
		"environment variable `REDIS_ADDR` not defined":              "REDIS_ADDR",
		"the config file is missing":                                 "",
		"environment variable foo is not set":                        "",
	} {
		assert.Equal(t, want, MissingEnvName(line), line)
	}
}
