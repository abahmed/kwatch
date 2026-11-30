package app

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

const digestNamespace = "kwatch"

func emptyDigestSecret() *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: digestKeySecret, Namespace: digestNamespace,
	}}
}

func secretDigestKey(t *testing.T, c *fake.Clientset) []byte {
	t.Helper()
	got, err := c.CoreV1().Secrets(digestNamespace).Get(
		context.Background(), digestKeySecret, metav1.GetOptions{})
	require.NoError(t, err)
	return got.Data[digestKeyField]
}

func TestDigestKeyMigratesFromStateAndStaysStable(t *testing.T) {
	state := openTestStore(t)
	legacy, err := diskState{store: state}.EnsureDigestKey()
	require.NoError(t, err)
	client := fake.NewSimpleClientset(emptyDigestSecret())
	ctx := context.Background()

	first := sourceDigestKey(ctx, state, client, digestNamespace)

	require.Equal(t, legacy, first, "digests must survive the move")
	require.Equal(t, legacy, secretDigestKey(t, client))
	var left []byte
	found, err := diskState{store: state}.get(stateDigestKey, &left)
	require.NoError(t, err)
	require.False(t, found, "the state file must no longer hold the key")
	second := sourceDigestKey(ctx, state, client, digestNamespace)
	require.Equal(t, legacy, second)
}

func TestDigestKeyIsCreatedInTheSecretOnFirstRun(t *testing.T) {
	state := openTestStore(t)
	client := fake.NewSimpleClientset(emptyDigestSecret())

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Len(t, key, digestKeySize)
	require.Equal(t, key, secretDigestKey(t, client))
	var inState []byte
	found, err := diskState{store: state}.get(stateDigestKey, &inState)
	require.NoError(t, err)
	require.False(t, found)
}

func TestDigestKeyCreatesAMissingSecret(t *testing.T) {
	state := openTestStore(t)
	client := fake.NewSimpleClientset()

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Equal(t, key, secretDigestKey(t, client))
}

func TestDigestKeySecretWinsOverStaleStateKey(t *testing.T) {
	state := openTestStore(t)
	_, err := diskState{store: state}.EnsureDigestKey()
	require.NoError(t, err)
	stored := make([]byte, digestKeySize)
	stored[0] = 7
	secret := emptyDigestSecret()
	secret.Data = map[string][]byte{digestKeyField: stored}
	client := fake.NewSimpleClientset(secret)

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Equal(t, stored, key)
	var inState []byte
	found, err := diskState{store: state}.get(stateDigestKey, &inState)
	require.NoError(t, err)
	require.False(t, found)
}

func TestDigestKeyStaysInStateWhenTheSecretIsForbidden(t *testing.T) {
	state := openTestStore(t)
	legacy, err := diskState{store: state}.EnsureDigestKey()
	require.NoError(t, err)
	client := fake.NewSimpleClientset()
	client.PrependReactor("*", "secrets",
		func(clienttesting.Action) (bool, runtime.Object, error) {
			return true, nil, apierrors.NewForbidden(
				corev1.Resource("secrets"), digestKeySecret,
				errors.New("no access"))
		})

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Equal(t, legacy, key, "monitoring keeps its stable key")
	var inState []byte
	found, err := diskState{store: state}.get(stateDigestKey, &inState)
	require.NoError(t, err)
	require.True(t, found, "the key must not be lost")
}
