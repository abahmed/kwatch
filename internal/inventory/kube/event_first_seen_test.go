package kube

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestEventNoteKeepsWhenLivenessFailuresBegan(t *testing.T) {
	first := time.Date(2026, 1, 1, 23, 47, 6, 0, time.UTC)
	last := first.Add(18*time.Minute + 38*time.Second)
	obs, ok := EventNote(&corev1.Event{
		InvolvedObject: corev1.ObjectReference{
			Kind: "Pod", Namespace: "kube-system", Name: "apiserver"},
		Type: corev1.EventTypeWarning, Reason: "Unhealthy", Count: 3,
		Message:        "Liveness probe failed: statuscode: 500",
		FirstTimestamp: metav1.NewTime(first),
		LastTimestamp:  metav1.NewTime(last),
	}, last)

	require.True(t, ok)
	assert.Equal(t, first, obs.Note.FirstSeen.UTC())
}
