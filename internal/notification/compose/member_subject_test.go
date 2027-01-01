package compose

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// rootedElsewhere is inc moved onto root, an object that is not the
// workload whose container has the finding: the root-cause side may
// group a container under its node or a Service.
func rootedElsewhere(inc incident.Incident,
	root inventory.EntityID) incident.Incident {
	inc.Root = root
	return inc
}

// A node is never titled with a container's CPU or readiness sentence:
// only the subject's own container's finding is "its" (owns).
func TestNodeLeadNeverTakesAContainersSentence(t *testing.T) {
	node := inventory.CoreID(kube.KindNode, "", "node-a")
	ready := probeIncident("ReadinessProbeFailed",
		detection.Evidence{Label: detection.EvidenceProbeCheck,
			Value: "http /readyz :8081"},
		detection.Evidence{Label: detection.EvidenceProbeResult,
			Value: "HTTP 500"})
	for name, p := range map[string]incident.Incident{
		"arch":  rootedElsewhere(archIncident(""), node),
		"probe": rootedElsewhere(ready, node),
	} {
		title := NewWriter("", nil).ProblemTitle(p, nil, writerNow)

		assert.NotContains(t, title, "its image", name)
		assert.NotContains(t, title, "its readiness check", name)
		assert.Contains(t, title, "node-a", name)
	}
}

// A Service root and a pod member: the pod's finding is said of the
// pod, never as the Service's own state.
func TestServiceLeadNamesThePodWhoseFindingItIs(t *testing.T) {
	svc := inventory.CoreID(kube.KindService, "shop", "lookup")
	pod := inventory.CoreID(kube.KindPod, "shop", "service-a-7d9f-a")
	p := incident.Incident{ID: "svc-1", Root: svc, Tier: incident.Notify,
		State: incident.Open, Opened: writerNow,
		Members: members(detection.Finding{Entity: pod,
			Reason: "Error", Severity: detection.Warning, Since: writerNow,
			Summary: "Pod exits with an error"})}

	title := NewWriter("", nil).ProblemTitle(p, nil, writerNow)

	assert.True(t, strings.HasPrefix(title, "Service lookup in shop is "+
		"failing; pod service-a-7d9f-a "), title)
	assert.NotContains(t, title, "lookup in shop exits")
}

// Without relations (an older record) the guard keeps only what a
// controller creates and names after itself: a name never makes an
// object of another kind the workload's.
func TestOwnsByNameKeepsCreatedObjectsOnly(t *testing.T) {
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	cron := inventory.CoreID(kube.KindCronJob, "shop", "backup")
	f := caseFacts{}
	assert.True(t, f.owns(deploy, inventory.CoreID(kube.KindPod, "shop",
		"service-a-7d9f-a")))
	assert.True(t, f.owns(deploy, inventory.EntityID{
		Kind: kube.KindContainer, Namespace: "shop", Name: "service-a-7d9f-a/c"}))
	assert.True(t, f.owns(cron, inventory.CoreID(kube.KindJob, "shop",
		"backup-2989")))
	assert.False(t, f.owns(deploy, inventory.CoreID(kube.KindService,
		"shop", "service-a")))
	assert.False(t, f.owns(deploy, inventory.CoreID(kube.KindHPA, "shop",
		"service-a")))
	assert.False(t, f.owns(deploy, inventory.CoreID(kube.KindConfigMap,
		"shop", "service-a-settings")))
	assert.False(t, f.owns(deploy, inventory.CoreID(kube.KindPod, "other",
		"service-a-7d9f-a")))
	assert.False(t, f.owns(inventory.CoreID(kube.KindNode, "", "service-a"),
		inventory.CoreID(kube.KindPod, "shop", "service-a-1")))
	assert.False(t, f.owns(inventory.CoreID(kube.KindSecret, "shop", "service-a"),
		inventory.CoreID(kube.KindPod, "shop", "service-a-1")))
}

// With relations, ownership follows them: the workload's own
// autoscaler and the Service selecting its pods are its own, whatever
// their names; a same-named object of another workload is not.
func TestOwnsFollowsRelations(t *testing.T) {
	deploy := inventory.CoreID(kube.KindDeployment, "shop", "service-a")
	other := inventory.CoreID(kube.KindDeployment, "shop", "service-a-admin")
	hpa := inventory.CoreID(kube.KindHPA, "shop", "frontend")
	svc := inventory.CoreID(kube.KindService, "shop", "service-a")
	pod := inventory.CoreID(kube.KindPod, "shop", "service-a-admin-5c-x")
	f := caseFacts{p: incident.Incident{Belongs: incident.Belongs{
		hpa: deploy, svc: other, pod: other}}}
	assert.True(t, f.owns(deploy, hpa))
	assert.False(t, f.owns(deploy, svc))
	assert.False(t, f.owns(deploy, pod),
		"named like service-a, owned by service-a-admin")
	assert.True(t, f.owns(other, pod))
}

// A Secret that does not exist is said to be missing, not to fail.
func TestMissingRootIsNotFailing(t *testing.T) {
	secret := inventory.CoreID(kube.KindSecret, "shop", "creds")
	pod := inventory.CoreID(kube.KindPod, "shop", "web-7d9f-a")
	p := incident.Incident{ID: "sec-1", Root: secret, Tier: incident.Notify,
		State: incident.Open, Opened: writerNow,
		Members: members(detection.Finding{Entity: pod,
			Reason: "ProjectedSecretMissing", Severity: detection.Critical,
			Since:   writerNow,
			Summary: "Pod references creds, which does not exist",
			Evidence: []detection.Evidence{
				{Label: "missing", Value: "creds"}}})}

	title := NewWriter("", nil).ProblemTitle(p, nil, writerNow)

	assert.True(t, strings.HasPrefix(title, "Secret creds in shop does "+
		"not exist; pod web-7d9f-a needs it"), title)
}

// Two crashing pods of one StatefulSet that a custom resource owns are
// one workload, the resource's own: folded by the cluster's relations
// when the impact lists no workload they are named after.
func TestAffectedCountsEachWorkloadOnce(t *testing.T) {
	cr := inventory.EntityID{Kind: "kafkacluster.kafka.example.com",
		Namespace: "data", Name: "events"}
	other := inventory.EntityID{Kind: cr.Kind, Namespace: "data",
		Name: "logs"}
	secret := inventory.CoreID(kube.KindSecret, "data", "tls")
	ids := []inventory.EntityID{
		{Kind: kube.KindContainer, Namespace: "data",
			Name: "events-kafka-0/app"},
		{Kind: kube.KindContainer, Namespace: "data",
			Name: "events-kafka-1/app"},
		inventory.CoreID(kube.KindPod, "data", "events-kafka-1"),
		inventory.CoreID(kube.KindPod, "data", "logs-kafka-0"),
	}
	var found []detection.Finding
	for _, id := range ids {
		found = append(found, detection.Finding{Entity: id,
			Reason: "CrashLoopBackOff"})
	}
	f := caseFacts{members: found[:3], p: incident.Incident{
		Impact: []inventory.EntityID{cr}, Belongs: incident.Belongs{
			ids[0]: cr, ids[1]: cr, ids[2]: cr, ids[3]: other}}}
	assert.Equal(t, 0, f.affected(cr), "all run under the subject")
	assert.Equal(t, 1, f.affected(secret))
	f.members = found
	assert.Equal(t, 2, f.affected(secret))
}
