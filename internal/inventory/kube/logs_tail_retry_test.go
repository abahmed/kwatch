package kube_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	ktesting "k8s.io/client-go/testing"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// serveTail makes the fake API serve body as the API server does: the
// last TailLines lines, then cut to LimitBytes from their start. It
// counts the reads.
func serveTail(client *fake.Clientset, body string, reads *int) {
	client.PrependReactor("get", "pods",
		func(action ktesting.Action) (bool, runtime.Object, error) {
			generic, ok := action.(ktesting.GenericAction)
			if !ok || action.GetSubresource() != "log" {
				return false, nil, nil
			}
			*reads++
			out := body
			opts, _ := generic.GetValue().(*corev1.PodLogOptions)
			if opts != nil && opts.TailLines != nil {
				lines := strings.SplitAfter(out, "\n")
				if lines[len(lines)-1] == "" {
					lines = lines[:len(lines)-1]
				}
				if n := int(*opts.TailLines); n < len(lines) {
					lines = lines[len(lines)-n:]
				}
				out = strings.Join(lines, "")
			}
			if opts != nil && opts.LimitBytes != nil &&
				int64(len(out)) > *opts.LimitBytes {
				out = out[:*opts.LimitBytes]
			}
			return true, &runtime.Unknown{Raw: []byte(out)}, nil
		})
}

// chatter is n log lines of size bytes each, then last.
func chatter(n, size int, last string) string {
	var b strings.Builder
	for i := range n {
		line := fmt.Sprintf("chatter %d ", i)
		b.WriteString(line + strings.Repeat("x", size-len(line)-1) + "\n")
	}
	return b.String() + last + "\n"
}

// A tail longer than the bytes asked for loses its end, where the crash
// message is: the reader asks again for fewer lines.
func TestLogReaderRereadsATailOverTheLimit(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p"))
	reads := 0
	serveTail(client, chatter(400, 2048, "panic: boom"), &reads)
	r := kube.LogReader{Client: client}

	lines := r.Lines(context.Background(),
		kube.ContainerID(testNamespace, "p", "app"))

	require.NotEmpty(t, lines)
	assert.Equal(t, "panic: boom", lines[len(lines)-1])
	assert.LessOrEqual(t, reads, 4, "the rereads are bounded")
}

// The sample of a running pod reads the newest lines of its window too.
func TestSampleLinesRereadATailOverTheLimit(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p"))
	reads := 0
	serveTail(client, chatter(1000, 600,
		"error: dial tcp 10.0.0.5:5432: connect: connection refused"),
		&reads)
	r := kube.LogReader{Client: client}

	lines, err := r.SampleLines(context.Background(),
		kube.ContainerID(testNamespace, "p", "app"), 2*time.Minute)

	require.NoError(t, err)
	require.NotEmpty(t, lines)
	assert.Contains(t, lines[len(lines)-1], "connection refused")
	assert.LessOrEqual(t, reads, 4, "the rereads are bounded")
}

// A run whose tail is cut down to fit is still a full tail: its first
// error line is read from its start.
func TestLinesFromStartKnowsARereadTailIsFull(t *testing.T) {
	client := fake.NewSimpleClientset(pod("p"))
	reads := 0
	body := "fatal: config missing\n" +
		chatter(80, 8<<10, "goroutine 1 [running]:")
	serveTail(client, body, &reads)
	r := kube.LogReader{Client: client}

	lines, err := r.CurrentLinesFromStart(context.Background(),
		kube.ContainerID(testNamespace, "p", "app"))

	require.NoError(t, err)
	require.NotEmpty(t, lines)
	assert.Equal(t, "fatal: config missing", lines[0])
}
