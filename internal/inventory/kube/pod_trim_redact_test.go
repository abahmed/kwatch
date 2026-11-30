package kube

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func initPod(command, args []string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: "shop", Name: "web"},
		Spec: corev1.PodSpec{InitContainers: []corev1.Container{
			{Name: "wait", Command: command, Args: args},
		}},
	}
}

func TestTrimPodRedactsInitContainerCredentials(t *testing.T) {
	pod := initPod(
		[]string{"sh", "-c"},
		[]string{"curl -H 'Authorization: Bearer abcdef123456secret' " +
			"https://db.shop.svc:5432 && PASSWORD=hunter2hunter2 run"})

	trimPod(pod)

	c := pod.Spec.InitContainers[0]
	joined := strings.Join(append(c.Command, c.Args...), " ")
	require.NotContains(t, joined, "abcdef123456secret")
	require.NotContains(t, joined, "hunter2hunter2")
	require.Contains(t, joined, "db.shop.svc:5432",
		"the Service the init container waits for must stay readable")
}

func TestTrimPodKeepsCleanInitWordsUnchanged(t *testing.T) {
	pod := initPod([]string{"sh", "-c"},
		[]string{"until nc -z db 5432; do sleep 1; done"})

	trimPod(pod)

	c := pod.Spec.InitContainers[0]
	require.Equal(t, []string{"sh", "-c"}, c.Command)
	require.Equal(t,
		[]string{"until nc -z db 5432; do sleep 1; done"}, c.Args)
}

func TestInitServiceCallsSurviveRedaction(t *testing.T) {
	pod := initPod([]string{"sh", "-c"},
		[]string{"wait-for db.shop.svc:5432 --token=supersecretvalue1"})

	trimPod(pod)

	calls := initServiceCalls(pod.Spec.InitContainers[0], "shop")
	require.NotEmpty(t, calls)
}

func TestTrimEnvDropsCredentialsFromConnectionStrings(t *testing.T) {
	env := []corev1.EnvVar{
		{Name: "DATABASE_URL",
			Value: "postgres://app:s3cretpw@db.example.com:5432/shop?x=1"},
		{Name: "CACHE_URL",
			Value: "redis://:tokenvalue@cache.shop.svc:6379"},
	}

	kept := trimEnv(env, "shop")

	for _, e := range kept {
		require.NotContains(t, e.Value, "s3cretpw")
		require.NotContains(t, e.Value, "tokenvalue")
		require.NotContains(t, e.Value, "app:")
	}
	require.Equal(t, "db.example.com:5432", kept[0].Value)
	endpoint, ok := dependencyIn(kept[0].Value)
	require.True(t, ok, "the dependency must still be read")
	require.Equal(t, "db.example.com:5432", endpoint)
}
