package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// registryUnexplainedHost is the registry of the scenario below.
const registryUnexplainedHost = "registry.example.com"

func registryUnexplainedScenarios() []scenario {
	return []scenario{twoMissingImagesHealthyRegistry(),
		registryHostAbsent()}
}

// twoMissingImagesHealthyRegistry: two Deployments of one registry roll
// out tags it does not have. At the first look the pods only say
// ImagePullBackOff, "Back-off pulling image": the kubelet's NotFound
// events come two minutes later. A pull with no cause text is no
// evidence against the registry, which serves every other pod. Each
// Deployment is its own root, and no message names the registry.
func twoMissingImagesHealthyRegistry() scenario {
	return scenario{
		expect: expectation{
			Name: "two-missing-images-healthy-registry",
			Description: "Two Deployments roll out image tags that do " +
				"not exist; at first the pods only show a pull " +
				"back-off, then NotFound events arrive and keep " +
				"coming. Other pods pull from the same registry fine.",
			Root:        "deployment/shop/builder",
			OtherRoots:  []string{"deployment/shop/shield"},
			Tier:        "notify",
			MaxMessages: 6, MaxPages: 2,
			MustNotBlame: []string{
				"registry//" + registryUnexplainedHost},
		},
		build: buildTwoMissingImages,
	}
}

func buildTwoMissingImages(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	repo := registryUnexplainedHost + "/shop/"
	builder := c.deployment("shop", "builder", repo+"builder:4", 2)
	shield := c.deployment("shop", "shield", repo+"shield:7", 2)
	healthy := []*workload{
		c.deployment("shop", "catalog", repo+"catalog:3", 2),
		c.deployment("shop", "search", repo+"search:2", 2),
	}
	all := append([]*workload{builder, shield}, healthy...)
	for _, w := range all {
		c.list(w.objects())
		c.list(w.pod(0, "n1"), w.pod(1, "n2"))
	}
	c.after(time.Minute)
	images := map[*workload]string{
		builder: repo + "builder:5", shield: repo + "shield:8"}
	for _, w := range []*workload{builder, shield} {
		image := images[w]
		rs := w.rollout(func(spec *corev1.PodSpec) {
			spec.Containers[0].Image = image
		})
		w.setReady(2)
		c.update(w.deployment)
		c.create(rs)
	}
	backoff := func(w *workload) *corev1.Pod {
		pod := w.pod(0, "n1", startedNow, waiting("ImagePullBackOff",
			"Back-off pulling image \""+images[w]+"\""))
		pod.CreationTimestamp = metav1.NewTime(c.now.Add(-time.Minute))
		return pod
	}
	for range 3 {
		c.update(backoff(builder), backoff(shield))
		c.after(40 * time.Second)
	}
	// The NotFound answers keep coming for far longer than the kubelet
	// needs to name a reason: the pulls that only back off in between
	// are the same mistake, and never the registry's.
	for n := range 24 {
		for _, w := range []*workload{builder, shield} {
			notFoundPull(c, w, images[w], n)
		}
		c.after(40 * time.Second)
	}
}

// notFoundPull is the kubelet's answer to a pull of a missing tag: the
// pod alternates between ErrImagePull and back-off, and each failed
// attempt is a Failed Warning event with the registry's NotFound.
func notFoundPull(c *cluster, w *workload, image string, attempt int) {
	detail := "rpc error: code = NotFound desc = failed to pull and " +
		"unpack image \"" + image + "\": failed to resolve reference \"" +
		image + "\": " + image + ": not found"
	state := waiting("ErrImagePull", detail)
	if attempt%2 == 1 {
		state = waiting("ImagePullBackOff",
			"Back-off pulling image \""+image+"\"")
	}
	pod := w.pod(0, "n1", startedNow, state)
	pod.CreationTimestamp = metav1.NewTime(c.now.Add(-3 * time.Minute))
	c.update(pod)
	if attempt%2 == 0 {
		c.warn(c.warningEvent(pod, "Pod", "Failed",
			"Failed to pull image \""+image+"\": "+detail, "kubelet",
			int32(attempt/2+1)))
	}
}
