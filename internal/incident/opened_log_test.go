package incident

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func captureKlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	klog.LogToStderr(false)
	klog.SetOutput(&out)
	t.Cleanup(func() {
		klog.Flush()
		klog.SetOutput(nil)
		klog.LogToStderr(true)
	})
	return &out
}

// An incident logs its open once at the default level, with its root,
// reason, tier and send time, however many findings join it.
func TestIncidentOpenLoggedOncePerIncident(t *testing.T) {
	out := captureKlog(t)
	r := newRig(t, Config{})
	pod := podSig("service-a")
	other := sig(entity(kube.KindPod, "service-a"),
		reasons.OOMKilled, detection.Warning)

	r.raise(at(0), pod)
	r.raise(at(time.Second), other)
	r.raise(at(2*time.Second), podSig("api"))
	klog.Flush()

	logged := out.String()
	assert.Equal(t, 2, strings.Count(logged, `"incident opened"`))
	serviceA := lineWith(logged, `name="service-a"`)
	assert.Contains(t, serviceA, `namespace="shop"`)
	assert.Contains(t, serviceA, `kind="pod"`)
	assert.Contains(t, serviceA, `reason="`+reasons.CrashLoopBackOff+`"`)
	assert.Contains(t, serviceA, `incident="`+r.idOf(pod.Entity)+`"`)
	assert.Contains(t, serviceA, `tier=`)
	assert.Contains(t, serviceA,
		`sendsAt="`+at(DefaultSettle).UTC().Format(time.RFC3339)+`"`)
}

// An incident that recovered while settling and fails again is revived
// under its ID. It is logged as opened again, so a log that said it
// resolved does not go on to show it sent with nothing between.
func TestRevivedIncidentLoggedAsOpenedAgain(t *testing.T) {
	out := captureKlog(t)
	r := newRig(t, Config{})
	pod := podSig("service-a")

	r.raise(at(0), pod)
	r.clear(at(time.Second), pod)
	r.tick(at(2 * time.Second))
	r.raise(at(3*time.Second), pod)
	klog.Flush()

	logged := out.String()
	id := r.idOf(pod.Entity)
	assert.Equal(t, 2, strings.Count(logged,
		`"incident opened" component="incident" operation="open" `+
			`incident="`+id+`"`), logged)
}

func lineWith(logged, needle string) string {
	for _, line := range strings.Split(logged, "\n") {
		if strings.Contains(line, "incident opened") &&
			strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}
