package kube_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The kubelet removed the previous run's log and says so in the body of
// an answer that is no error: the last run's log is then the one to read.
func TestLogReaderReadsTheLastRunWhenThePreviousLogIsGone(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p"))
	client.PrependReactor("get", "pods",
		func(a ktesting.Action) (bool, runtime.Object, error) {
			g, ok := a.(ktesting.GenericAction)
			if !ok || a.GetSubresource() != "log" {
				return false, nil, nil
			}
			opts, _ := g.GetValue().(*corev1.PodLogOptions)
			body := "httpd: bind: Address already in use\n"
			if opts.Previous {
				body = "unable to retrieve container logs for " +
					"containerd://5526848a"
			}
			return true, &runtime.Unknown{Raw: []byte(body)}, nil
		})
	logs := kube.LogReader{Client: client}
	id := kube.ContainerID(testNamespace, "p", "app")

	lines := logs.Lines(context.Background(), id)
	_, err := logs.PreviousLines(context.Background(), id)

	assert.Equal(t, "httpd: bind: Address already in use",
		kube.FirstErrorLine(lines))
	require.Error(t, err)
	assert.True(t, kube.IsAbsent(err))
}
