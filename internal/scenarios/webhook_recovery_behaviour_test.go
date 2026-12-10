package scenarios

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	discoveryv1 "k8s.io/api/discovery/v1"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/replay"
)

// A fail-closed validating webhook's backend pods stop being ready, so
// creates are refused; then the pods become ready again and the slice
// says so. The incident must resolve: the webhook calls a healthy
// backend again, and nothing is failing any more.
func TestWebhookBackendUnreadyThenRecoveredResolves(t *testing.T) {
	c := newCluster(scenarioStart, "")
	hook, orders := buildWebhookBackendUnready(c)
	c.after(10 * time.Minute)
	recoverWebhookBackend(c, hook, orders)

	result := replayLog(t, c.log(), replay.Options{Tail: 2 * time.Hour})

	assertWebhookOutageResolves(t, result)
}

// The same outage, but the backend recovers before the Service's own
// no-ready-endpoints finding could be raised: the webhook alert was
// raised through the refused creates alone. Recovery must still resolve
// it; nothing else about the backend ever had a finding to clear.
func TestWebhookBackendBlipWithRejectionsResolves(t *testing.T) {
	c := newCluster(scenarioStart, "")
	hook, orders := buildWebhookBackendUnready(c)
	// Recovery 40 seconds after the outage began, before the Service
	// detector's one-minute sustain raises a finding of its own.
	c.after(40 * time.Second)
	recoverWebhookBackend(c, hook, orders)

	result := replayLog(t, c.log(), replay.Options{Tail: 2 * time.Hour})

	assertWebhookOutageResolves(t, result)
}

// The same outage, but kwatch restarts while it is open: the first
// session announces it and persists its state, the second restores it,
// re-lists the still-broken cluster, and then sees the backend recover.
// The restored incident must resolve in the second session.
func TestWebhookBackendRecoveryAfterRestartResolves(t *testing.T) {
	store := newPersistingStore()
	c := newCluster(scenarioStart, "")
	hook, orders := buildWebhookBackendUnready(c)
	c.after(10 * time.Minute)
	first := c.log()
	firstRun := restartReplay(t, first, store, replay.Options{
		SyncAt: first.Start, Tail: 5 * time.Minute})
	announced := announcedIDs(firstRun)
	require.NotEmpty(t, announced, "the first session announced nothing")

	restartAt := firstRun.End.Add(restartGap)
	again := newCluster(scenarioStart, "")
	again.now = restartAt
	again.list(remaining(c)...)
	hook.c, orders.c = again, again
	again.after(3 * time.Minute)
	recoverWebhookBackend(again, hook, orders)
	log := again.log()
	log.Start = restartAt.UTC()
	secondRun := restartReplay(t, log, store, replay.Options{
		SyncAt: restartAt, Tail: 2 * time.Hour})

	resolved := map[string]bool{}
	for _, d := range secondRun.Decisions {
		if d.Action == incident.Resolve {
			resolved[d.Incident.ID] = true
		}
	}
	for id := range announced {
		assert.True(t, resolved[id],
			"restored incident %s was never resolved: %s",
			id, describeDecisions(secondRun))
	}
	for _, p := range secondRun.Incidents {
		assert.NotEqual(t, incident.Open, p.State,
			"incident %s rooted at %s is still open at the end",
			p.ID, p.Root.String())
	}
}

// The backend recovers while kwatch is down: the second session restores
// the announced incident, re-lists an already-healthy cluster, and never
// sees the webhook finding again. After the restore grace the incident
// must still resolve instead of staying open forever.
func TestWebhookBackendRecoveredWhileKwatchDownResolves(t *testing.T) {
	store := newPersistingStore()
	c := newCluster(scenarioStart, "")
	hook, orders := buildWebhookBackendUnready(c)
	c.after(10 * time.Minute)
	first := c.log()
	firstRun := restartReplay(t, first, store, replay.Options{
		SyncAt: first.Start, Tail: 5 * time.Minute})
	announced := announcedIDs(firstRun)
	require.NotEmpty(t, announced, "the first session announced nothing")

	// The backend heals during the gap; the second session's initial
	// list only ever shows the healthy cluster.
	recoverWebhookBackend(c, hook, orders)
	restartAt := firstRun.End.Add(restartGap)
	again := newCluster(scenarioStart, "")
	again.now = restartAt
	again.list(remaining(c)...)
	again.after(time.Minute)
	log := again.log()
	log.Start = restartAt.UTC()
	secondRun := restartReplay(t, log, store, replay.Options{
		SyncAt: restartAt, Tail: 2 * time.Hour})

	resolved := map[string]bool{}
	for _, d := range secondRun.Decisions {
		if d.Action == incident.Resolve {
			resolved[d.Incident.ID] = true
		}
	}
	for id := range announced {
		assert.True(t, resolved[id],
			"restored incident %s was never resolved: %s",
			id, describeDecisions(secondRun))
	}
	for _, p := range secondRun.Incidents {
		assert.NotEqual(t, incident.Open, p.State,
			"incident %s rooted at %s is still open at the end",
			p.ID, p.Root.String())
	}
}

// A fail-closed webhook whose rules cover only custom resources kwatch
// cannot see (here: an operator's own CRDs, with the CRD kind never
// synced) loses its backend's ready pods, and no request is refused:
// kwatch says it cannot tell whether the rules match objects that exist
// now. When the backend pods become ready again, the alert must resolve:
// the unverifiable rule reach only affects the wording and severity,
// while the backend's readiness is fully known from the EndpointSlices.
func TestWebhookOnUnwatchedCustomResourcesRecoveryResolves(t *testing.T) {
	deps := newDependencies(kube.KindCRD)
	deps.Store = &memoryStore{}
	c := newCluster(scenarioStart, "")
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	hook := c.deployment("kargo", "kargo-webhooks-server",
		"registry.example.com/kargo:1.8", 2)
	c.list(hook.objects())
	pods := []*corev1.Pod{hook.pod(0, "n1"), hook.pod(1, "n2")}
	c.list(pods[0], pods[1])
	c.list(clusterService(c, "kargo", "kargo-webhooks-server", 443))
	c.list(clusterSlice(c, "kargo", "kargo-webhooks-server", pods...))
	c.list(withRules(clusterValidatingHook(c, "kargo",
		"stage.kargo.akuity.io", "kargo", "kargo-webhooks-server"),
		"kargo.akuity.io", "stages"))
	c.after(time.Minute)

	// The backend pods run but stop being ready; the slice says so.
	c.update(hook.pod(0, "n1", notReady), hook.pod(1, "n2", notReady))
	hook.setReady(0)
	c.update(hook.objects())
	c.update(unreadyClusterSlice(c, "kargo", "kargo-webhooks-server",
		hook.pod(0, "n1", notReady), hook.pod(1, "n2", notReady)))
	c.after(30 * time.Minute)

	// Recovery: the pods are ready again and the slice says so.
	c.update(pods[0], pods[1])
	hook.setReady(2)
	c.update(hook.objects())
	c.update(clusterSlice(c, "kargo", "kargo-webhooks-server", pods...))

	result, err := replay.Run(context.Background(), c.log(), deps,
		replay.Options{Tail: 2 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}

	assertWebhookOutageResolves(t, result)
}

// assertWebhookOutageResolves checks the webhook outage was announced
// and that every announced incident later resolved: the cluster is
// fully healthy when the replay ends.
func assertWebhookOutageResolves(t *testing.T, result replay.Result) {
	t.Helper()
	announced := map[string]string{}
	for _, d := range decisionsOf(result, incident.Announce, "") {
		announced[d.Incident.ID] = d.Incident.Root.String()
	}
	require.NotEmpty(t, announced, "the webhook outage was never announced")
	resolved := map[string]bool{}
	for _, d := range decisionsOf(result, incident.Resolve, "") {
		resolved[d.Incident.ID] = true
	}
	for id, root := range announced {
		assert.True(t, resolved[id],
			"incident %s rooted at %s was announced but never resolved",
			id, root)
	}
	for _, p := range result.Incidents {
		assert.NotEqual(t, incident.Open, p.State,
			"incident %s rooted at %s is still open at the end",
			p.ID, p.Root.String())
	}
}

// buildWebhookBackendUnready lists a fail-closed validating webhook
// whose backend serves, then has both backend pods stop being ready and
// the API server refuse creates because the webhook cannot be called.
// It returns the webhook's workload and the one whose creates failed.
func buildWebhookBackendUnready(c *cluster) (hook, orders *workload) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	hook = c.deployment("policy-system", "policy-webhook",
		"registry.example.com/policy-webhook:0.9", 2)
	c.list(hook.objects())
	pods := []*corev1.Pod{hook.pod(0, "n1"), hook.pod(1, "n2")}
	c.list(pods[0], pods[1])
	c.list(clusterService(c, "policy-system", "policy-webhook", 8443))
	c.list(clusterSlice(c, "policy-system", "policy-webhook", pods...))
	c.list(withRules(clusterValidatingHook(c, "policy-validator",
		"validate.policy.example.com", "policy-system", "policy-webhook"),
		"", "pods"))
	orders = c.deployment("shop", "orders", "registry.example.com/o:2", 2)
	c.list(orders.objects())
	c.list(orders.pod(0, "n1"), orders.pod(1, "n2"))
	c.after(time.Minute)

	// The backend pods run but stop being ready; the slice says so.
	c.update(hook.pod(0, "n1", notReady), hook.pod(1, "n2", notReady))
	hook.setReady(0)
	c.update(hook.objects())
	c.update(unreadyClusterSlice(c, "policy-system", "policy-webhook",
		hook.pod(0, "n1", notReady), hook.pod(1, "n2", notReady)))
	c.after(15 * time.Second)

	// A scale-up's creates are refused while the webhook has no backend.
	message := "Internal error occurred: failed calling webhook " +
		"\"validate.policy.example.com\": failed to call webhook: Post " +
		"\"https://" + c.n("policy-webhook") + "." + c.n("policy-system") +
		".svc:8443/validate?timeout=10s\": connect: connection refused"
	setReplicas(orders, 4)
	orders.setReady(2)
	c.update(orders.objects())
	c.warn(c.warningEvent(orders.replicaSet, "ReplicaSet",
		"FailedCreate", "Error creating: "+message,
		"replicaset-controller", 1))
	return hook, orders
}

// recoverWebhookBackend makes the webhook's backend pods ready again,
// with the slice saying so, and lets the refused creates succeed.
func recoverWebhookBackend(c *cluster, hook, orders *workload) {
	pods := []*corev1.Pod{hook.pod(0, "n1"), hook.pod(1, "n2")}
	c.update(pods[0], pods[1])
	hook.setReady(2)
	c.update(hook.objects())
	c.update(clusterSlice(c, "policy-system", "policy-webhook", pods...))
	c.list(orders.pod(2, "n1"), orders.pod(3, "n2"))
	orders.setReady(4)
	c.update(orders.objects())
}

// unreadyClusterSlice is clusterSlice with every endpoint unready: the
// pods exist but none of them serves.
func unreadyClusterSlice(
	c *cluster, namespace, service string, pods ...*corev1.Pod,
) *discoveryv1.EndpointSlice {
	slice := clusterSlice(c, namespace, service, pods...)
	for i := range slice.Endpoints {
		slice.Endpoints[i].Conditions.Ready = boolPtr(false)
	}
	return slice
}
