package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestRuntimeTextStartsAtTheErrorItself(t *testing.T) {
	text := runtimeText("failed to create containerd task: failed to " +
		"create shim task: OCI runtime create failed: runc create " +
		"failed: unable to start container process: container init was " +
		"OOM-killed (memory limit too low?): unknown")
	assert.Equal(t, "container init was OOM-killed (memory limit too "+
		"low?): unknown", text)
	assert.True(t, KilledAtInit(text))
	assert.False(t, KilledAtInit("exec: \"api\": not found"))
}

func TestAContainerThatNeverStartedHasNoStart(t *testing.T) {
	at := func(y int) *corev1.ContainerStateTerminated {
		return &corev1.ContainerStateTerminated{StartedAt: metav1.NewTime(
			time.Date(y, 2, 25, 13, 0, 0, 0, time.UTC))}
	}
	assert.False(t, ranSince(at(1970)))
	assert.False(t, ranSince(&corev1.ContainerStateTerminated{}))
	assert.True(t, ranSince(at(2026)))
}
