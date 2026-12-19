package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"

	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// deadRuleScenarios pin rules that no other scenario ever fired. Each
// one is the incident the rule exists for, labelled by what an SRE
// would change.
func deadRuleScenarios() []scenario {
	return append([]scenario{
		volumeAttachedToOldNode(),
		cronConfigMapEditedHoursBefore(),
		accountNeverGranted(),
		corednsNeverReady(),
	}, toolScenarios()...)
}

// volumeAttachedToOldNode: a one-replica API keeps its state on a
// ReadWriteOnce volume. Its old pod is gone from n1, but the volume's
// attachment is still on n1, so the new pod on n2 cannot attach it. No
// pod holds the volume any more; n1 is what still does.
func volumeAttachedToOldNode() scenario {
	return scenario{
		expect: expectation{
			Name: "multi-attach-held-by-old-node-attachment",
			Description: "A new pod cannot attach a ReadWriteOnce " +
				"volume because its attachment is still on the node " +
				"the old pod ran on; no pod there mounts it.",
			Root: "node//n1", Tier: "notify", MaxMessages: 2,
			MustNotBlame: []string{"node//n2", "storageclass//fast",
				"deployment/shop/api"},
			Tail: duration(time.Minute),
		},
		build: buildAttachedToOldNode,
	}
}

func buildAttachedToOldNode(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	claim := storageBoundClaim(c, "shop", "data", "fast", "20Gi", "pv-data")
	c.list(scheduleClass(c, "fast", storagev1.VolumeBindingImmediate),
		storageVolume(c, claim, "pv-data"), claim)
	w := c.deployment("shop", "api", "registry.example.com/api:1", 1)
	storageMount(w, claim.Name)
	c.list(w.objects())
	old := w.pod(0, "n1")
	c.list(old)
	volume := "pv-data"
	c.list(&storagev1.VolumeAttachment{
		ObjectMeta: c.meta("", "csi-data"),
		Spec: storagev1.VolumeAttachmentSpec{
			Attacher: "ebs.csi.example.com", NodeName: c.n("n1"),
			Source: storagev1.VolumeAttachmentSource{
				PersistentVolumeName: &volume}},
		Status: storagev1.VolumeAttachmentStatus{Attached: true}})
	c.after(time.Hour)
	c.remove(old)
	w.setReady(0)
	c.update(w.objects())
	fresh := w.pod(0, "n2", waiting("ContainerCreating", ""))
	c.create(fresh)
	attachEvents(c, fresh, 10)
}

// cronConfigMapEditedHoursBefore: the invoice-sync CronJob reads its
// endpoint from ConfigMap sync-settings when a run starts. bob changes
// the endpoint; the nightly run fails hours later and nothing read the
// ConfigMap in between. The ConfigMap edit is the cause, not the
// CronJob, whose template did not change.
func cronConfigMapEditedHoursBefore() scenario {
	return scenario{
		expect: expectation{
			Name: "cron-configmap-edited-hours-before",
			Description: "A CronJob run fails hours after the " +
				"ConfigMap it reads was edited and no run read it in " +
				"between.",
			Root: "configmap/service-c/sync-settings", Tier: "notify",
			MaxMessages: 2, Tail: duration(10 * time.Minute),
		},
		build: buildCronConfigMapEdited,
	}
}

func buildCronConfigMapEdited(c *cluster) {
	settings := configMap(c, "service-c", "sync-settings",
		map[string]string{"endpoint": "https://sync.example.com/v1"})
	cron := scheduleCronJob(c, "service-c", "invoice-sync", "0 2 * * *")
	spec := &cron.Spec.JobTemplate.Spec.Template.Spec
	spec.Containers[0].Env = []corev1.EnvVar{{Name: "SYNC_ENDPOINT",
		ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.
			ConfigMapKeySelector{LocalObjectReference: corev1.
			LocalObjectReference{Name: "sync-settings"},
			Key: "endpoint"}}}}
	c.list(c.node("n1", "zone-a"), settings, cron)
	c.after(20 * time.Minute)
	change := last(c, settings)
	change.Data["endpoint"] = "https://sync-v2.example.com/v1"
	editedBy(c, change, "bob")
	c.update(change)
	c.after(3 * time.Hour)
	failedAt := c.now
	job := jobOf(c, cron, "invoice-sync-2", failedAt)
	job.Status.Failed = 4
	job.Status.Conditions = ambiguousJobFailed(failedAt)
	c.list(job)
	c.after(10 * time.Minute)
}

// accountNeverGranted: the api Deployment runs as ServiceAccount api,
// which exists but which no RoleBinding or ClusterRoleBinding names;
// the only binding of the namespace is service-a's. Both api replicas
// crash with "forbidden" for that account. No binding was changed, so
// the account's missing grant is the root, not the Deployment.
func accountNeverGranted() scenario {
	return scenario{
		expect: expectation{
			Name: "service-account-without-any-binding-forbidden",
			Description: "A ServiceAccount that no binding names runs " +
				"pods that crash with forbidden errors; no binding " +
				"was edited or deleted.",
			Root: "serviceaccount/shop/api", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{"deployment/shop/api", "node//n1",
				"node//n2", "rolebinding/shop/service-a-config-reader"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
			c.list(&corev1.ServiceAccount{
				ObjectMeta: c.meta("shop", "api")},
				&corev1.ServiceAccount{
					ObjectMeta: c.meta("shop", "service-a")})
			c.list(accessRoleBinding(c, "service-a-config-reader",
				"service-a"))
			api := c.deployment("shop", "api",
				"registry.example.com/api:4.2", 2)
			configTemplate(api, func(spec *corev1.PodSpec) {
				spec.ServiceAccountName = "api"
			})
			c.list(api.objects())
			c.list(api.pod(0, "n1"), api.pod(1, "n2"))
			c.after(time.Minute)
			message := "Error: configmaps \"api-settings\" is " +
				"forbidden: User \"system:serviceaccount:" +
				c.n("shop") + ":api\" cannot get resource " +
				"\"configmaps\" in API group \"\" in the namespace \"" +
				c.n("shop") + "\""
			accessCrash(c, api, message)
		},
	}
}

// corednsNeverReady: a small cluster runs CoreDNS as one replica. After
// an add-on reinstall the pod runs but never passes its readiness probe,
// so the cluster DNS Service has no endpoint and the probe of cluster
// names fails. Cluster DNS is the root, not the node or the Deployment
// whose pod runs.
func corednsNeverReady() scenario {
	return scenario{
		expect: expectation{
			Name: "coredns-single-replica-never-ready",
			Description: "The only CoreDNS pod runs but never becomes " +
				"ready after an add-on reinstall; the probe of " +
				"cluster names fails.",
			Root: "cluster-dns//cluster-dns", Tier: "page",
			MaxMessages: 3, Tail: duration(5 * time.Minute),
			MustNotBlame: []string{"node//n1"},
		},
		build: buildCorednsNeverReady,
	}
}

func buildCorednsNeverReady(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	c.probe(kube.ClusterDNS, "lookup kubernetes.default.svc.cluster."+
		"local on 10.96.0.10:53: read udp 10.244.1.7:41234->"+
		"10.96.0.10:53: i/o timeout")
	dns := c.deployment("kube-system", "coredns",
		"registry.k8s.io/coredns/coredns:v1.11.1", 1)
	dns.setReady(0)
	c.list(dns.objects())
	pod := dns.pod(0, "n1", notReady)
	c.list(pod)
	svc := clusterService(c, "kube-system", "kube-dns", 53)
	svc.Spec.ClusterIP = "10.96.0.10"
	c.list(svc, clusterSlice(c, "kube-system", "kube-dns"))
	for n := int32(1); n <= 25; n++ {
		c.after(time.Minute)
		gapKubelet(c, last(c, pod), "Unhealthy", "Readiness probe "+
			"failed: HTTP probe failed with statuscode: 503", n)
		c.probe(kube.ClusterDNS, "lookup kubernetes.default.svc."+
			"cluster.local on 10.96.0.10:53: read udp 10.244.1.7:41234"+
			"->10.96.0.10:53: i/o timeout")
	}
}
