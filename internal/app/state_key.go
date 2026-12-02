package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/storage"
)

const (
	// stateKeySecret holds the state encryption key in kwatch's own
	// namespace. The manifests ship it pre-created and empty, and RBAC
	// grants get and update on this name only, like kwatch-digest-key.
	stateKeySecret = "kwatch-state-key"
	// stateKeyField is the Secret key holding the raw key bytes.
	stateKeyField = "state-key"
	// stateKeyTimeout bounds the Secret read and write.
	stateKeyTimeout = 15 * time.Second
)

// errStateKey marks a state encryption key that cannot be used. It stops
// the start: kwatch never falls back to a plaintext file when asked to
// encrypt.
var errStateKey = errors.New("state encryption key unavailable")

// stateCipher returns the cipher for the state file. With encryption on
// it loads the key from the Secret, creating one when the shipped Secret
// is empty, and fails when the Secret cannot be used. With it off it
// still loads an existing key, so a file that was encrypted can be read
// and written back plain; no key then means no cipher, and a file that
// holds sealed values fails to open with a clear error.
func stateCipher(
	ctx context.Context, client kubernetes.Interface, namespace string,
	enabled bool,
) (*storage.Cipher, error) {
	if client == nil {
		if enabled {
			return nil, fmt.Errorf("%w: no Kubernetes client", errStateKey)
		}
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, stateKeyTimeout)
	defer cancel()
	secrets := client.CoreV1().Secrets(namespace)
	secret, err := secrets.Get(ctx, stateKeySecret, metav1.GetOptions{})
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, stateKeyError(enabled, err)
	}
	if err == nil {
		if key := secret.Data[stateKeyField]; len(key) > 0 {
			return cipherOf(key)
		}
	} else {
		secret = nil
	}
	if !enabled {
		return nil, nil
	}
	key := make([]byte, storage.KeySize)
	if _, err = rand.Read(key); err != nil {
		return nil, fmt.Errorf("%w: %w", errStateKey, err)
	}
	key, err = storeKeyField(ctx, secrets, secret, namespace,
		stateKeySecret, stateKeyField, key)
	if err != nil {
		return nil, stateKeyError(true, err)
	}
	klog.InfoS("created the state encryption key", "component", "state",
		"operation", "encryption", "secret", stateKeySecret)
	return cipherOf(key)
}

func cipherOf(key []byte) (*storage.Cipher, error) {
	c, err := storage.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("%w: Secret %s holds an invalid key: %w",
			errStateKey, stateKeySecret, err)
	}
	return c, nil
}

func stateKeyError(enabled bool, err error) error {
	if !enabled {
		klog.ErrorS(err, "state key Secret unreadable; an encrypted "+
			"state file cannot be opened", "component", "state",
			"operation", "encryption", "secret", stateKeySecret)
		return nil
	}
	return fmt.Errorf("%w: state.encryption.enabled needs the Secret %s "+
		"in kwatch's namespace with get and update access (%v); "+
		"refusing to store state in plaintext", errStateKey,
		stateKeySecret, err)
}
