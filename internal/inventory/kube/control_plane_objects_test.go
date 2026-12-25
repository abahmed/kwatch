package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The count of stored objects is read under its older and its newer
// name, also from a server that reports both, and with the time of the
// count behind the value.
func TestStoredObjectsAreReadUnderBothNames(t *testing.T) {
	older := "apiserver_storage_objects{resource=\"replicasets.apps\"} 448\n"
	newer := "apiserver_resource_objects{group=\"apps\"," +
		"resource=\"replicasets\"} 448 1766520000000\n"
	for name, body := range map[string]string{
		"older": older, "newer": newer, "both": older + newer,
	} {
		r := scanControlPlane([]byte(body))
		assert.Equal(t, map[string]float64{"replicasets.apps": 448},
			r.objects, name)
	}
}
