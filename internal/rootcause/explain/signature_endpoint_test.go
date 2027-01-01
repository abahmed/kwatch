package explain

import (
	"fmt"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// cacheDownLine is the start-up error every workload logs while the
// cache host it needs is not reachable yet.
const cacheDownLine = "Unhandled exception. CacheConnectionException: " +
	"It was not possible to connect to the cache server(s). " +
	"UnableToConnect on db.example.internal:7700/Interactive"

var (
	cacheHost = inventory.CoreID(kube.KindExternalEndpoint, "",
		"db.example.internal:7700")
	cacheSignature = inventory.CoreID(KindFailureSignature, "",
		"unhandled exception. cacheconnectionexception: it was not "+
			"possible to connect to the cache server(s). "+
			"unabletoconnect on db.example.internal:7700/interactive")
)

// cacheDownStorm makes crashes workloads crash with cacheDownLine as
// their error, and kills workloads by liveness with the line only in
// their previous log, and returns their containers.
func cacheDownStorm(f *fixture, crashes, kills int) []inventory.EntityID {
	var out []inventory.EntityID
	for i := 0; i < crashes; i++ {
		c := containerOf(f.workload("shop", fmt.Sprintf("crash%d", i),
			1)[0])
		f.failError(c, detection.ModeCrashLoop, cacheDownLine)
		out = append(out, c)
	}
	for i := 0; i < kills; i++ {
		c := containerOf(f.workload("media", fmt.Sprintf("kill%d", i),
			1)[0])
		f.failWith(c, detection.ModeProbeLiveness)
		f.observe(c, map[string]inventory.Value{
			kube.AttrLastErrorLine: inventory.Text(cacheDownLine)})
		out = append(out, c)
	}
	return out
}

// One start-up error names the cache host the pods cannot reach: some
// pods crash on it, others hang until liveness kills them. The host is
// the cause of every one of them, not the words they share, and it is
// one cause, not one for the crashes and one for the kills.
func TestSharedErrorNamingFailingEndpointBlamesTheEndpoint(t *testing.T) {
	f := newFixture(t)
	effects := cacheDownStorm(f, 3, 3)

	e := f.explain()

	for _, effect := range effects {
		c := requireCause(t, e, effect, cacheHost.String())
		if c.Mode != ModeEndpointFailing+"."+endpointUnreachable {
			t.Fatalf("mode = %q, want the unreachable class", c.Mode)
		}
	}
	if got := causes(e); len(got) != 1 {
		t.Fatalf("causes = %v, want only the endpoint", got)
	}
}

// Only liveness kills so far, the first pods of the storm to fail:
// their own log names the host, so the first page names it too.
func TestLivenessKillsNamingFailingEndpointBlameIt(t *testing.T) {
	f := newFixture(t)
	effects := cacheDownStorm(f, 0, SignatureMinWorkloads)

	e := f.explain()

	for _, effect := range effects {
		requireCause(t, e, effect, cacheHost.String())
	}
}

// Detect, don't predict: kwatch's own probe reaches the host, so it is
// not failing, and the kills stay with the error they share.
func TestLivenessKillsKeepSignatureWhenEndpointAnswers(t *testing.T) {
	f := newFixture(t)
	effects := cacheDownStorm(f, 0, SignatureMinWorkloads)
	f.observe(cacheHost, map[string]inventory.Value{
		kube.AttrHealthy: inventory.Bool(true)})

	e := f.explain()

	for _, effect := range effects {
		requireCause(t, e, effect, cacheSignature.String())
	}
}
