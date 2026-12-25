package kube

import (
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
)

const (
	// AttrDataMounts are the paths, comma separated, where a container
	// mounts volumes that keep data (a claim's) to read and write.
	AttrDataMounts = "mounts.data"
	// AttrRunsAs says as whom such a container uses its files, by the pod's
	// settings: "user 1000 and no fsGroup".
	AttrRunsAs = "runs.as"
)

// setDataMounts records the volumes a container keeps data on.
func setDataMounts(
	attrs map[string]inventory.Value, pod *corev1.Pod, c corev1.Container,
) {
	var paths []string
	for _, m := range dataMounts(claimVolumes(pod), c) {
		paths = append(paths, m.MountPath)
	}
	if len(paths) == 0 {
		return
	}
	attrs[AttrDataMounts] = inventory.Text(strings.Join(paths, ","))
	attrs[AttrRunsAs] = inventory.Text(runsAs(pod, c))
}

func runsAs(pod *corev1.Pod, c corev1.Container) string {
	var user, group *int64
	if sc := pod.Spec.SecurityContext; sc != nil {
		user, group = sc.RunAsUser, sc.FSGroup
	}
	if sc := c.SecurityContext; sc != nil && sc.RunAsUser != nil {
		user = sc.RunAsUser
	}
	who, files := "the image's user", "no fsGroup"
	if user != nil {
		who = "user " + strconv.FormatInt(*user, 10)
	}
	if group != nil {
		files = "fsGroup " + strconv.FormatInt(*group, 10)
	}
	return who + " and " + files
}

func claimVolumes(pod *corev1.Pod) map[string]bool {
	claims := map[string]bool{}
	for _, v := range pod.Spec.Volumes {
		claims[v.Name] = v.PersistentVolumeClaim != nil || v.Ephemeral != nil
	}
	return claims
}

// dataMounts are the mounts of a container that write to a claim.
func dataMounts(
	claims map[string]bool, c corev1.Container,
) []corev1.VolumeMount {
	var out []corev1.VolumeMount
	for _, m := range c.VolumeMounts {
		if claims[m.Name] && !m.ReadOnly && m.MountPath != "" {
			out = append(out, corev1.VolumeMount{Name: m.Name,
				MountPath: m.MountPath})
		}
	}
	return out
}
