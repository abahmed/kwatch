package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestCommandAddressesReadOnlyWhatIsSurelyAnAddress(t *testing.T) {
	got := commandAddresses([]string{"sh", "-c",
		"wget -qO- http://orders.shop.svc.cluster.local:8080/health"},
		[]string{"--db=postgres://app:s3cret@db:5432/app?ssl=off",
			"--cache=redis.shop.svc:6379", "--workers=4",
			"--listen=0.0.0.0:8080", "/etc/app.conf"})
	assert.Equal(t, []string{
		"http://orders.shop.svc.cluster.local:8080",
		"postgres://db:5432", "redis.shop.svc:6379"}, got)
	assert.Equal(t, got, commandAddresses(got, nil))
}

func TestPodCallsWhatItsTrimmedCommandNames(t *testing.T) {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "front"},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{
			Name: "app", Image: "app:1",
			Args: []string{"--upstream=http://orders.shop.svc:8080",
				"--api=https://api.example.com", "--token=abc"},
		}}},
	}
	want := "shop/orders:8080"
	assert.Equal(t, want, serviceCallsText(podServiceCalls(pod)))
	pod.Spec.Containers[0].Command = commandWords(&pod.Spec.Containers[0])
	pod.Spec.Containers[0].Args = nil
	assert.NotContains(t, pod.Spec.Containers[0].Command, "--token=abc")
	assert.Equal(t, want, serviceCallsText(podServiceCalls(pod)))
}

func TestStoreExporterKeepsTheStoreItIsGiven(t *testing.T) {
	c := corev1.Container{Name: "exporter",
		Image: "danielqsj/kafka-exporter:v1",
		Args:  []string{"--kafka.server=kafka:9092"}}
	assert.Contains(t, commandWords(&c), "--kafka.server=kafka:9092")
}
