package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFirstErrorLineReadsPastALineThatOnlyAnnounces(t *testing.T) {
	assert.Equal(t, "All host(s) tried for db query failed "+
		"(tried: prod-db:3333)", FirstErrorLine([]string{
		"Java Network Exception: ",
		"All host(s) tried for db query failed (tried: prod-db:3333)"}))
	assert.Equal(t, "error while loading:", FirstErrorLine([]string{
		"error while loading:", "at main.go:12"}))
}
