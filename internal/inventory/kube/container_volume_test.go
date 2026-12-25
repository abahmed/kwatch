package kube

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

func TestDataMountsAreTheWritableClaimsOfAContainer(t *testing.T) {
	user, group := int64(999), int64(2000)
	claim := &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}
	pod := &corev1.Pod{Spec: corev1.PodSpec{Volumes: []corev1.Volume{
		{Name: "data", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: claim}},
		{Name: "seed", VolumeSource: corev1.VolumeSource{
			PersistentVolumeClaim: claim}},
		{Name: "tmp", VolumeSource: corev1.VolumeSource{
			EmptyDir: &corev1.EmptyDirVolumeSource{}}},
	}}}
	c := corev1.Container{VolumeMounts: []corev1.VolumeMount{
		{Name: "data", MountPath: "/data"}, {Name: "tmp", MountPath: "/tmp"},
		{Name: "seed", MountPath: "/seed", ReadOnly: true}}}
	attrs := map[string]inventory.Value{}

	setDataMounts(attrs, pod, c)

	assert.Equal(t, inventory.Text("/data"), attrs[AttrDataMounts])
	assert.Equal(t, inventory.Text("the image's user and no fsGroup"),
		attrs[AttrRunsAs])

	pod.Spec.SecurityContext = &corev1.PodSecurityContext{FSGroup: &group}
	c.SecurityContext = &corev1.SecurityContext{RunAsUser: &user}
	assert.Equal(t, "user 999 and fsGroup 2000", runsAs(pod, c))

	none := map[string]inventory.Value{}
	setDataMounts(none, pod, corev1.Container{})
	assert.Empty(t, none)
}
