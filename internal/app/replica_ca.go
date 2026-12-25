package app

import (
	"context"
	"fmt"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"

	"github.com/abahmed/kwatch/internal/replica"
)

const (
	// replicaCASecret holds the private CA of kwatch's own replicas. The
	// chart ships it empty, like kwatch-state-key.
	replicaCASecret = "kwatch-replica-ca"
	replicaCAField  = "ca.pem"
)

// replicaCA loads the CA, making one when the Secret is empty. Replicas
// that start together end with the same one (storeKeyField).
func replicaCA(
	ctx context.Context, client kubernetes.Interface, namespace string,
	now time.Time,
) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, stateKeyTimeout)
	defer cancel()
	secrets := client.CoreV1().Secrets(namespace)
	secret, err := secrets.Get(ctx, replicaCASecret, metav1.GetOptions{})
	switch {
	case apierrors.IsNotFound(err):
		secret = nil
	case err != nil:
		return nil, fmt.Errorf("read Secret %s: %w", replicaCASecret, err)
	case len(secret.Data[replicaCAField]) > 0:
		return secret.Data[replicaCAField], nil
	}
	ca, err := replica.NewCA(now)
	if err != nil {
		return nil, err
	}
	ca, err = storeKeyField(ctx, secrets, secret, namespace,
		replicaCASecret, replicaCAField, ca)
	if err != nil {
		return nil, fmt.Errorf("write Secret %s: %w", replicaCASecret, err)
	}
	return ca, nil
}
