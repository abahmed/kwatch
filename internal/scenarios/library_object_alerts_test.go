package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	storagev1 "k8s.io/api/storage/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// objectAlertScenarios are objects that are wrong on their own: no pod
// fails yet, and the object says what is wrong with it.
func objectAlertScenarios() []scenario {
	return []scenario{limitRangeContradicts(), limitRangeSound(),
		podSecurityLevelMistyped(), volumeNeverAttaches(),
		snapshotReportsError(), nodeNeverLeaves()}
}

func limitRangeStory(e expectation, minimum string) scenario {
	return scenario{expect: e.tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(5 * time.Minute)
			c.create(&corev1.LimitRange{ObjectMeta: c.meta("shop", "bounds"),
				Spec: corev1.LimitRangeSpec{Limits: []corev1.LimitRangeItem{{
					Type: corev1.LimitTypeContainer,
					Min: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse(minimum)},
					Max: corev1.ResourceList{
						corev1.ResourceMemory: resource.MustParse("1Gi")},
				}}}})
		}}
}

func limitRangeContradicts() scenario {
	return limitRangeStory(g2Exp("limit-range-minimum-above-maximum",
		"A LimitRange asks for a minimum above its maximum: no pod can "+
			"satisfy it.", "limitrange/shop/bounds", "notify", "node//n1"),
		"2Gi")
}

// limitRangeSound is its look-alike.
func limitRangeSound() scenario {
	return limitRangeStory(g2Quiet("limit-range-minimum-below-maximum",
		"A LimitRange with sound bounds is created."), "64Mi")
}

func podSecurityLevelMistyped() scenario {
	return scenario{
		expect: g2Exp("pod-security-level-mistyped",
			"A namespace's Pod Security level is a word that does not "+
				"exist.", "namespace//shop", "notify", "node//n1").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			ns := &corev1.Namespace{ObjectMeta: c.meta("", "shop")}
			ns.Status.Phase = corev1.NamespaceActive
			c.list(ns)
			c.after(5 * time.Minute)
			edited := ns.DeepCopy()
			edited.Labels = map[string]string{
				"pod-security.kubernetes.io/enforce": "restrictd"}
			c.update(edited)
		},
	}
}

func volumeNeverAttaches() scenario {
	return scenario{
		expect: g2Exp("volume-attachment-keeps-failing",
			"The storage driver cannot attach a volume to its node.",
			"volumeattachment//csi-4f2a", "notify", "node//n1").
			tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(5 * time.Minute)
			volume := c.n("pv-data")
			va := &storagev1.VolumeAttachment{
				ObjectMeta: c.meta("", "csi-4f2a"),
				Spec: storagev1.VolumeAttachmentSpec{
					Attacher: "ebs.csi.example.com", NodeName: c.n("n1"),
					Source: storagev1.VolumeAttachmentSource{
						PersistentVolumeName: &volume}}}
			c.create(va)
			c.after(time.Minute)
			failed := va.DeepCopy()
			failed.Status.AttachError = &storagev1.VolumeError{
				Time: metav1.NewTime(c.now),
				Message: "rpc error: code = Internal desc = volume is in " +
					"a state that does not allow attaching"}
			c.update(failed)
		},
	}
}

func snapshotReportsError() scenario {
	return scenario{
		expect: g2Exp("volume-snapshot-reports-error",
			"A VolumeSnapshot carries the error of its driver.",
			"volumesnapshot.snapshot.storage.k8s.io/shop/nightly", "notify",
			"node//n1").tail(10 * time.Minute),
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.after(5 * time.Minute)
			c.create(gap6Snapshot(c, "nightly", map[string]any{
				"readyToUse": false, "error": map[string]any{
					"time": c.now.UTC().Format(time.RFC3339),
					"message": "Failed to check and update snapshot " +
						"content: snapshot quota exceeded"}}))
		},
	}
}

// nodeNeverLeaves: a node's deletion is asked for and something holds it.
func nodeNeverLeaves() scenario {
	return scenario{
		expect: g2Exp("node-deletion-never-finishes",
			"A node is being deleted for an hour: a finalizer holds it.",
			"node//n1", "digest", "node//n2").tail(time.Hour),
		build: func(c *cluster) {
			node := c.node("n1", "zone-a")
			c.list(node, c.node("n2", "zone-b"))
			c.after(5 * time.Minute)
			leaving := node.DeepCopy()
			stamp := metav1.NewTime(c.now)
			leaving.DeletionTimestamp = &stamp
			leaving.Finalizers = []string{"cloud.example.com/instance"}
			leaving.Spec.Unschedulable = true
			c.update(leaving)
		},
	}
}
