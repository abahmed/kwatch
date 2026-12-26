package app

import (
	"crypto/rand"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/abahmed/kwatch/internal/storage"
)

var stateNow = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)

// withStateKey makes the side readers see a state key Secret holding a
// new key, and returns the cipher for it.
func withStateKey(t *testing.T) *storage.Cipher {
	t.Helper()
	t.Setenv("POD_NAMESPACE", "kwatch")
	key := make([]byte, storage.KeySize)
	_, err := rand.Read(key)
	require.NoError(t, err)
	cipher, err := storage.NewCipher(key)
	require.NoError(t, err)
	client := fake.NewSimpleClientset(&corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: stateKeySecret, Namespace: "kwatch"},
		Data: map[string][]byte{stateKeyField: key},
	})
	useSideClient(t, client)
	return cipher
}

func useSideClient(t *testing.T, client kubernetes.Interface) {
	t.Helper()
	old := sideKubeClient
	sideKubeClient = func() kubernetes.Interface { return client }
	t.Cleanup(func() { sideKubeClient = old })
}

func encrypted(c *storage.Cipher) storage.Options {
	return storage.Options{
		Now: func() time.Time { return stateNow }, Cipher: c, Encrypt: true,
	}
}

func TestSideCipherLoadsAnExistingKeyAndNeverCreatesOne(t *testing.T) {
	want := withStateKey(t)
	got := SideCipher()
	require.NotNil(t, got)
	require.Equal(t, want.KeyID(), got.KeyID())

	useSideClient(t, fake.NewSimpleClientset(emptyKeySecret()))
	require.Nil(t, SideCipher())
}

func TestLastGoodReadsAnEncryptedStateFile(t *testing.T) {
	cipher := withStateKey(t)
	path := filepath.Join(t.TempDir(), "state.db")
	store, err := storage.Open(path, encrypted(cipher))
	require.NoError(t, err)
	_, err = store.Claim()
	require.NoError(t, err)
	require.NoError(t, diskState{store: store}.put(
		stateOverlayLastGood, `{"app":{}}`))
	require.NoError(t, store.Close())

	spec, ok := readLastGood(path, time.Now)
	require.True(t, ok)
	require.JSONEq(t, `{"app":{}}`, string(spec))

	useSideClient(t, fake.NewSimpleClientset())
	_, ok = readLastGood(path, time.Now)
	require.False(t, ok, "no key reads as no spec, without a crash")
}
