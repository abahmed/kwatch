package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	clienttesting "k8s.io/client-go/testing"
)

func fastDigestRetry(t *testing.T) {
	t.Helper()
	old := digestReadBackoff
	digestReadBackoff = time.Millisecond
	t.Cleanup(func() { digestReadBackoff = old })
}

// failGets makes the first n Gets of the Secret fail with err.
func failGets(c *fake.Clientset, n int, err error) *int {
	calls := 0
	c.PrependReactor("get", "secrets",
		func(clienttesting.Action) (bool, runtime.Object, error) {
			calls++
			if calls <= n {
				return true, nil, err
			}
			return false, nil, nil
		})
	return &calls
}

func TestDigestKeyRetriesATransientSecretError(t *testing.T) {
	fastDigestRetry(t)
	state := openTestStore(t)
	stored := make([]byte, digestKeySize)
	stored[0] = 9
	secret := emptyDigestSecret()
	secret.Data = map[string][]byte{digestKeyField: stored}
	client := fake.NewSimpleClientset(secret)
	failGets(client, 2, errors.New("timeout"))

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Equal(t, stored, key)
}

func TestDigestKeyNeverMintsAKeyWhenTheSecretStaysUnreadable(t *testing.T) {
	fastDigestRetry(t)
	state := openTestStore(t) // migrated: no key in the state file
	client := fake.NewSimpleClientset(emptyDigestSecret())
	calls := failGets(client, digestReadAttempts,
		errors.New("apiserver down"))

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Nil(t, key, "a per-process key, not a saved one")
	require.Equal(t, digestReadAttempts, *calls)
	var inState []byte
	found, err := diskState{store: state}.get(stateDigestKey, &inState)
	require.NoError(t, err)
	require.False(t, found, "no key may be saved in the state file")
	require.Empty(t, secretDigestKey(t, client), "nor in the Secret")
}

func TestDigestKeyUsesTheStateKeyWhenTheSecretStaysUnreadable(t *testing.T) {
	fastDigestRetry(t)
	state := openTestStore(t)
	legacy, err := diskState{store: state}.EnsureDigestKey()
	require.NoError(t, err)
	client := fake.NewSimpleClientset(emptyDigestSecret())
	failGets(client, 100, errors.New("apiserver down"))

	key := sourceDigestKey(context.Background(), state, client,
		digestNamespace)

	require.Equal(t, legacy, key)
}

func TestDigestKeyRetryStopsWithTheContext(t *testing.T) {
	old := digestReadBackoff
	digestReadBackoff = time.Hour
	t.Cleanup(func() { digestReadBackoff = old })
	client := fake.NewSimpleClientset(emptyDigestSecret())
	calls := failGets(client, 100, errors.New("down"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := getDigestSecret(ctx, client.CoreV1().Secrets(digestNamespace))

	require.Error(t, err)
	require.Equal(t, 1, *calls)
}

func TestStoreKeyFieldUsesTheKeyAnotherWriterStored(t *testing.T) {
	theirs := make([]byte, digestKeySize)
	theirs[0] = 5
	mine := make([]byte, digestKeySize)
	mine[0] = 6
	for name, conflict := range map[string]error{
		"conflict": apierrors.NewConflict(
			corev1.Resource("secrets"), digestKeySecret,
			errors.New("stale")),
		"exists": apierrors.NewAlreadyExists(
			corev1.Resource("secrets"), digestKeySecret),
	} {
		t.Run(name, func(t *testing.T) {
			winner := emptyDigestSecret()
			winner.Data = map[string][]byte{digestKeyField: theirs}
			client := fake.NewSimpleClientset(winner)
			verb := "update"
			var existing *corev1.Secret
			if name == "exists" {
				verb = "create"
			} else {
				existing = emptyDigestSecret()
			}
			client.PrependReactor(verb, "secrets",
				func(clienttesting.Action) (bool, runtime.Object, error) {
					return true, nil, conflict
				})

			got, err := storeKeyField(context.Background(),
				client.CoreV1().Secrets(digestNamespace), existing,
				digestNamespace, digestKeySecret, digestKeyField, mine)

			require.NoError(t, err)
			require.Equal(t, theirs, got)
		})
	}
}
