package scenarios

import (
	"time"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// endpointStartScenarios are start-up failures whose shared error line
// names the host outside the cluster the services cannot reach.
func endpointStartScenarios() []scenario {
	return []scenario{endpointStartLivenessFirst()}
}

// stateHost is the host outside the cluster every service needs at
// start-up.
const stateHost = "state.example.internal:7700"

// stateDownLine is the first error line each service logs while
// stateHost does not answer.
const stateDownLine = "Unhandled exception. ConnectionException: It " +
	"was not possible to connect to the server(s). UnableToConnect on " +
	stateHost

// stateDownSignature is the failure signature stateDownLine makes.
const stateDownSignature = "failure-signature//unhandled exception. " +
	"connectionexception: it was not possible to connect to the " +
	"server(s). unabletoconnect on " + stateHost

// endpointStartLivenessFirst: the cluster wakes up before the host its
// services need is reachable. Three services hang at start-up until
// their liveness probe kills them; two more begin to crash-loop on the
// same error a few minutes later. Every one of them logs the same first
// error line, which names the host. The host is the one root from the
// first message on; the shared line is its evidence, never a page of
// its own.
func endpointStartLivenessFirst() scenario {
	notBlamed := []string{"node//n1", "node//n2", stateDownSignature}
	for _, app := range endpointStartApps {
		notBlamed = append(notBlamed, "deployment/"+app)
	}
	return scenario{
		expect: expectation{
			Name: "endpoint-start-liveness-first",
			Description: "Services killed by liveness at start-up, then " +
				"others crash-looping, all log one error line naming " +
				"the host outside the cluster they cannot reach.",
			Root: "external-endpoint//" + stateHost, Tier: "notify",
			MaxMessages: 3, MustNotBlame: notBlamed,
			Tail: duration(10 * time.Minute),
		},
		build: buildEndpointStart,
	}
}

// endpointStartApps are the services, one replica each: the first
// three are killed by liveness, the last two crash.
var endpointStartApps = []string{"shop/cart", "shop/orders",
	"media/thumbs", "service-c/ledger", "service-c/invoicer"}

func buildEndpointStart(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-b"))
	var pool []*workload
	for _, app := range endpointStartApps {
		w := coldStartApp(c, app)
		c.update(w.pod(0, endpointStartNode(len(pool)), startedNow))
		pool = append(pool, w)
	}
	c.after(time.Minute)
	for round := int32(1); round <= 6; round++ {
		for i, w := range pool {
			endpointStartFail(c, w, i, round)
		}
		c.after(80 * time.Second)
	}
	for i, w := range pool {
		c.update(w.pod(0, endpointStartNode(i), startedNow))
		w.setReady(1)
		c.update(w.objects())
	}
	c.after(5 * time.Minute)
}

// endpointStartFail moves service i one round further: the first three
// are killed by liveness from the first round, the others crash from
// the fourth. Each failure logs stateDownLine.
func endpointStartFail(c *cluster, w *workload, i int, round int32) {
	killed := i < 3
	if !killed && round < 4 {
		return
	}
	state := liveKilled(round, 70*time.Second)
	if !killed {
		state = crashLoop(1, "Error", "", round-3)
	}
	pod := w.pod(0, endpointStartNode(i), createdAt(c.start), state)
	c.update(pod)
	if killed {
		livenessKill(c, pod)
	}
	c.emit(kube.CrashLogObservation(
		kube.ContainerID(pod.Namespace, pod.Name, "app"), c.now,
		[]string{"info: starting", stateDownLine}))
	w.setReady(0)
	c.update(w.objects())
}

// endpointStartNode spreads the services over both nodes.
func endpointStartNode(i int) string {
	return []string{"n1", "n2"}[i%2]
}
