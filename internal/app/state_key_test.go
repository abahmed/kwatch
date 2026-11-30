package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

func emptyKeySecret() *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: stateKeySecret, Namespace: "kwatch"}}
}

func TestStateCipherCreatesTheKeyOnceAndReusesIt(t *testing.T) {
	client := fake.NewSimpleClientset(emptyKeySecret())
	first, err := stateCipher(context.Background(), client, "kwatch", true)
	require.NoError(t, err)
	require.NotNil(t, first)
	again, err := stateCipher(context.Background(), client, "kwatch", true)
	require.NoError(t, err)
	assert.Equal(t, first.KeyID(), again.KeyID())
	off, err := stateCipher(context.Background(), client, "kwatch", false)
	require.NoError(t, err)
	require.NotNil(t, off, "a disabled start still reads an existing key")
	assert.Equal(t, first.KeyID(), off.KeyID())
}

func TestStateCipherRefusesPlaintextWhenTheSecretIsUnavailable(t *testing.T) {
	client := fake.NewSimpleClientset()
	client.PrependReactor("*", "secrets",
		func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, nil, errors.New("forbidden")
		})
	c, err := stateCipher(context.Background(), client, "kwatch", true)
	require.ErrorIs(t, err, errStateKey)
	assert.Nil(t, c)
	assert.Contains(t, err.Error(), "refusing to store state in plaintext")
	c, err = stateCipher(context.Background(), client, "kwatch", false)
	assert.NoError(t, err)
	assert.Nil(t, c, "disabled and unreadable is not an error")
}

func TestStateCipherDisabledWithoutKeyHasNoCipher(t *testing.T) {
	client := fake.NewSimpleClientset(emptyKeySecret())
	c, err := stateCipher(context.Background(), client, "kwatch", false)
	require.NoError(t, err)
	assert.Nil(t, c)
	got, err := client.CoreV1().Secrets("kwatch").Get(
		context.Background(), stateKeySecret, metav1.GetOptions{})
	require.NoError(t, err)
	assert.Empty(t, got.Data, "disabled never writes a key")
}

func TestStateCipherRejectsAMalformedKey(t *testing.T) {
	s := emptyKeySecret()
	s.Data = map[string][]byte{stateKeyField: []byte("short")}
	_, err := stateCipher(context.Background(),
		fake.NewSimpleClientset(s), "kwatch", true)
	require.ErrorIs(t, err, errStateKey)
}
