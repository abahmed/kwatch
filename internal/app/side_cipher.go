package app

import (
	"context"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/kubeclient"
	"github.com/abahmed/kwatch/internal/storage"
)

// sideKubeClient builds the Kubernetes client the side readers of the
// state file use to fetch the state key. Tests replace it.
var sideKubeClient = inClusterClient

func inClusterClient() kubernetes.Interface {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		return nil
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil
	}
	return client
}

// SideCipher is the cipher for reading a state file that may hold sealed
// values, from a process that is not the leader: the edition peek, the
// last good KwatchConfig and `kwatch replay-export`. They run in the pod,
// so they load the state key from its Secret. It never creates a key.
// With no key available (outside a cluster, no access, no key yet) it
// returns nil and an encrypted file then fails to open, which each
// caller handles.
func SideCipher() *storage.Cipher {
	client := sideKubeClient()
	if client == nil {
		return nil
	}
	cipher, err := stateCipher(
		context.Background(), client, kubeclient.GetNamespace(), false)
	if err != nil {
		klog.V(2).InfoS("state key not loaded for a read-only open",
			"component", "state", "error", err.Error())
		return nil
	}
	return cipher
}
