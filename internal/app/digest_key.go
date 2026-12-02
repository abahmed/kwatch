package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/storage"
)

// stateDigestKey is where releases before the digest key Secret kept the
// key for Secret and ConfigMap value digests. It is read once to migrate
// the key into the Secret, then removed; it is also the fallback while the
// Secret cannot be used.
const stateDigestKey = "inventory.digest-key"

const digestKeySize = 32

const (
	// digestKeySecret holds the key in kwatch's own namespace. The
	// manifests ship it pre-created and empty, and RBAC grants get and
	// update on this name only.
	digestKeySecret = "kwatch-digest-key"
	// digestKeyField is the Secret key holding the raw key bytes.
	digestKeyField = "digest-key"
)

// EnsureDigestKey returns the stored digest key, creating and storing a
// random one on first use. The same key across restarts keeps Secret and
// ConfigMap digests comparable, so changes made while kwatch was down are
// found and unchanged objects are not reported. A store reset makes a new
// key, which is fine: a reset forgets the old digests anyway.
func (d diskState) EnsureDigestKey() ([]byte, error) {
	var key []byte
	found, err := d.get(stateDigestKey, &key)
	if err != nil {
		return nil, err
	}
	if found && len(key) == digestKeySize {
		return key, nil
	}
	key = make([]byte, digestKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := d.put(stateDigestKey, key); err != nil {
		return nil, err
	}
	return key, nil
}

// sourceDigestKey loads the digest key for this session. The key lives in
// a Kubernetes Secret, so a copy of the state volume holds the digests
// without the key that makes them guessable. The Secret read is retried a
// few times. Only when RBAC does not grant the Secret (forbidden) does the
// key stay in the state file, as before the Secret existed. When the read
// keeps failing for another reason (an API outage) the key the state file
// still holds is used as it is; with none there, a per-process key is used
// and nothing is saved: a new persisted key would make every Secret and
// ConfigMap digest differ from the stored ones, now and at the next start.
// A per-process key means digests recorded before this start no longer
// match, so every Secret and ConfigMap can read as changed once. The
// comparison runs inside the informer transform against the digests the
// model persisted and has no per-session switch, so it cannot be skipped.
func sourceDigestKey(
	ctx context.Context, state *storage.Store,
	client kubernetes.Interface, namespace string,
) []byte {
	disk := diskState{store: state}
	if client != nil {
		key, err := disk.secretDigestKey(
			ctx, client.CoreV1().Secrets(namespace), namespace)
		if err == nil {
			return key
		}
		var read digestReadError
		if errors.As(err, &read) && !apierrors.IsForbidden(err) {
			return disk.unsavedDigestKey(err)
		}
		klog.ErrorS(err, "digest key Secret unavailable; keeping the key "+
			"in the state file", "component", "pipeline",
			"operation", "digest_key", "secret", digestKeySecret)
	}
	key, err := disk.EnsureDigestKey()
	if err != nil {
		klog.ErrorS(err, "load digest key; using a per-process key",
			"component", "pipeline", "operation", "digest_key")
		return nil
	}
	return key
}

// unsavedDigestKey is the key for a session whose Secret read failed: the
// state file's key when it has one, else nil (a per-process key). Neither
// path writes anything.
func (d diskState) unsavedDigestKey(cause error) []byte {
	var key []byte
	found, err := d.get(stateDigestKey, &key)
	if err == nil && found && len(key) == digestKeySize {
		klog.ErrorS(cause, "digest key Secret unreadable; using the key "+
			"in the state file", "component", "pipeline",
			"operation", "digest_key", "secret", digestKeySecret)
		return key
	}
	klog.ErrorS(cause, "digest key Secret unreadable; using a "+
		"per-process key, so Secret and ConfigMap changes made while "+
		"kwatch was down may show once", "component", "pipeline",
		"operation", "digest_key", "secret", digestKeySecret)
	return nil
}

// digestReadError marks a failed read of the digest key Secret, as
// opposed to a failed write of it.
type digestReadError struct{ error }

func (e digestReadError) Unwrap() error { return e.error }

const digestReadAttempts = 4

// digestReadBackoff is the first wait between reads; it doubles. Tests
// shorten it.
var digestReadBackoff = 300 * time.Millisecond

// getDigestSecret reads the digest key Secret, retrying a failure other
// than NotFound or Forbidden with a doubling wait while ctx allows.
func getDigestSecret(
	ctx context.Context, secrets secretClient,
) (*corev1.Secret, error) {
	wait := digestReadBackoff
	for attempt := 1; ; attempt++ {
		secret, err := secrets.Get(ctx, digestKeySecret, metav1.GetOptions{})
		if err == nil || apierrors.IsNotFound(err) ||
			apierrors.IsForbidden(err) || attempt == digestReadAttempts {
			return secret, err
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, err
		case <-timer.C:
		}
		wait *= 2
	}
}

// digestSecrets is the part of the Secret API the digest key uses.
type digestSecrets interface {
	secretClient
	Create(context.Context, *corev1.Secret, metav1.CreateOptions) (
		*corev1.Secret, error)
}

// secretDigestKey returns the key held in the digest key Secret. A key
// that only the state file has (an install from before the Secret) moves
// into the Secret, so digests stay comparable across the migration, and is
// removed from the state file once the Secret holds it. The state file
// keeps the key whenever the Secret write fails.
func (d diskState) secretDigestKey(
	ctx context.Context, secrets digestSecrets, namespace string,
) ([]byte, error) {
	secret, err := getDigestSecret(ctx, secrets)
	if err != nil && !apierrors.IsNotFound(err) {
		return nil, digestReadError{err}
	}
	if err == nil {
		if key := secret.Data[digestKeyField]; len(key) == digestKeySize {
			d.dropStateDigestKey()
			return key, nil
		}
	} else {
		secret = nil
	}
	key, err := d.migratingKey()
	if err != nil {
		return nil, err
	}
	key, err = storeDigestKey(ctx, secrets, secret, namespace, key)
	if err != nil {
		return nil, err
	}
	if len(key) != digestKeySize {
		return nil, errors.New("digest key Secret holds a key of the " +
			"wrong size")
	}
	d.dropStateDigestKey()
	return key, nil
}

// migratingKey is the key the state file holds, or a new random one.
func (d diskState) migratingKey() ([]byte, error) {
	var key []byte
	found, err := d.get(stateDigestKey, &key)
	if err != nil {
		return nil, err
	}
	if found && len(key) == digestKeySize {
		return key, nil
	}
	key = make([]byte, digestKeySize)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	return key, nil
}

// storeDigestKey writes key into the digest key Secret and returns the key
// the Secret holds, which is another one when a second kwatch stored first.
func storeDigestKey(
	ctx context.Context, secrets digestSecrets, existing *corev1.Secret,
	namespace string, key []byte,
) ([]byte, error) {
	return storeKeyField(ctx, secrets, existing, namespace,
		digestKeySecret, digestKeyField, key)
}

// storeKeyField writes key into field of the named Secret: an update of
// the shipped empty Secret, or a create when it does not exist and the
// ServiceAccount may create it. When another writer got there first (a
// conflict or an existing Secret) it reads the Secret again and returns the
// key found there, so both writers end up with the same key.
func storeKeyField(
	ctx context.Context, secrets digestSecrets, existing *corev1.Secret,
	namespace, name, field string, key []byte,
) ([]byte, error) {
	var err error
	if existing == nil {
		_, err = secrets.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name: name, Namespace: namespace,
				Labels: map[string]string{
					"app.kubernetes.io/name": "kwatch",
				},
			},
			Type: corev1.SecretTypeOpaque,
			Data: map[string][]byte{field: key},
		}, metav1.CreateOptions{})
	} else {
		if existing.Data == nil {
			existing.Data = map[string][]byte{}
		}
		existing.Data[field] = key
		_, err = secrets.Update(ctx, existing, metav1.UpdateOptions{})
	}
	if err == nil {
		return key, nil
	}
	if !apierrors.IsConflict(err) && !apierrors.IsAlreadyExists(err) {
		return nil, err
	}
	current, getErr := secrets.Get(ctx, name, metav1.GetOptions{})
	if getErr != nil || len(current.Data[field]) == 0 {
		return nil, err
	}
	return current.Data[field], nil
}

// dropStateDigestKey removes the legacy copy of the key from the state
// file. A failure is logged only: the next start tries again.
func (d diskState) dropStateDigestKey() {
	values := storage.StateValues[json.RawMessage](d.store)
	if err := values.Delete(stateDigestKey); err != nil {
		klog.ErrorS(err, "remove the digest key from the state file",
			"component", "pipeline", "operation", "digest_key")
	}
}
