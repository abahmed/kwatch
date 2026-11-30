package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"k8s.io/klog/v2"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A cause whose evidence ages out while the failure goes on is not a
// new story: the incident moves to its own workload with no cause, and
// a "cause revised" saying nothing is known would only take back what
// the thread said. The thread keeps its words until a different cause
// is found or the incident resolves.
func TestWithdrawnCauseSendsNoRevision(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	node := entity(kube.KindNode, "n1")
	r.cause(serviceA.Entity, node, "node n1 is out of memory")
	r.raise(at(0), serviceA)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")

	delete(r.rule.causes, serviceA.Entity)
	r.apply(at(5*time.Minute), detection.Changed, serviceA)

	wantNone(t, r.tick(at(5*time.Minute+DefaultReviseSettle)))
	wantNone(t, r.tick(at(7*time.Minute)))
	assert.Equal(t, 1, len(r.m.Export()))
}

// A revision that finds a different cause is still news.
func TestReplacedCauseStillSendsRevision(t *testing.T) {
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	r.cause(serviceA.Entity, entity(kube.KindNode, "n1"), "node n1 is down")
	r.raise(at(0), serviceA)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")

	r.cause(serviceA.Entity, entity(kube.KindNode, "n2"), "node n2 is down")
	r.apply(at(5*time.Minute), detection.Changed, serviceA)

	wantAction(t, r.tick(at(5*time.Minute+DefaultReviseSettle)),
		Update, ReasonCauseRevised)
}

// The revision it does not send is logged with why, so an operator can
// tell a skipped revision from a lost one.
func TestWithdrawnCauseLogsTheSkippedRevision(t *testing.T) {
	out := captureKlog(t)
	r := newRig(t, Config{})
	serviceA := podSig("service-a")
	node := entity(kube.KindNode, "n1")
	r.cause(serviceA.Entity, node, "node n1 is out of memory")
	r.raise(at(0), serviceA)
	wantAction(t, r.tick(at(DefaultSettle)), Announce, "settled")

	delete(r.rule.causes, serviceA.Entity)
	r.apply(at(5*time.Minute), detection.Changed, serviceA)
	wantNone(t, r.tick(at(5*time.Minute+DefaultReviseSettle)))
	klog.Flush()

	assert.Contains(t, out.String(), `"incident cause revision not sent"`)
	assert.Contains(t, out.String(),
		`why="cause withdrawn with nothing new to say"`)
}
