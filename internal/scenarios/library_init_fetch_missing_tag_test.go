package scenarios

import (
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// initFetchFromMissingTagBackend: initFetchFromUnpullableBackend as a
// failed release leaves it. The web-builder Deployment's pod runs an
// image tag its registry does not have: every pull ends NotFound, the
// kubelet's back-off note quotes that answer, and the Deployment is
// past its progress deadline. The init container of web, a routed
// Deployment whose name starts the builder's, downloads from the
// builder's Service and is refused. One incident, rooted at the
// builder, whose cause is its own pull: the tag is not in the
// registry.
func initFetchFromMissingTagBackend() scenario {
	return scenario{
		expect: expectation{
			Name: "init-fetch-from-missing-tag-backend",
			Description: "The init container of a routed Deployment " +
				"is refused by a Service whose only pod runs an " +
				"image tag the registry does not have, past the " +
				"Deployment's progress deadline; one incident, " +
				"rooted at the Service's Deployment, says the tag " +
				"is not in the registry.",
			Root: "deployment/shop/web-builder",
			Tier: "page", MaxMessages: 5, MaxPages: 2, Alone: true,
			MustNotBlame: []string{"node//n1", "node//n2",
				"service/shop/web-builder", "deployment/shop/web"},
			Tail: duration(10 * time.Minute),
		},
		build: buildInitFetchMissingTag,
	}
}

// missingTagImage is the builder's image: its tag is not in the
// registry.
const missingTagImage = "registry.example.com/web:1.8.2"

// missingTagError is the runtime's answer to every pull of it.
const missingTagError = "rpc error: code = NotFound desc = failed to " +
	"pull and unpack image \"" + missingTagImage + "\": failed to " +
	"resolve reference \"" + missingTagImage + "\": " + missingTagImage +
	": not found"

func buildInitFetchMissingTag(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	b := missingTagBuilder(c)
	w := c.deployment("shop", "web", "registry.example.com/web:1.8.1", 2)
	configTemplate(w, func(spec *corev1.PodSpec) {
		spec.InitContainers = []corev1.Container{{
			Name: "fetch-model", Image: "busybox:1.36",
			Command: []string{"sh", "-c"},
			Args: []string{fmt.Sprintf(fetchLoop,
				c.n("web-builder"))},
		}}
	})
	w.setReady(0)
	c.list(w.objects())
	born := createdAt(c.start.Add(-4 * time.Hour))
	pods := []*corev1.Pod{
		w.pod(0, "n1", born, initRun("", 24, 0)),
		w.pod(1, "n2", born, initRun("", 24, 0))}
	c.list(pods[0], pods[1], clusterService(c, "shop", "web", 8080),
		trafficUnreadySlice(c, "web", pods...),
		trafficIngress(c, "web", ""))
	pulls := &missingTagPull{c: c, b: b, next: c.now.Add(time.Minute)}
	pulls.wait(20 * time.Second)
	fetchLogRead(c, pods)
	pulls.wait(4*time.Minute + 40*time.Second)
	for restarts := int32(25); c.now.Before(c.start.Add(time.Hour)); {
		fetchTurn(c, w, pods, pulls, restarts)
		restarts++
	}
}

// missingTagBuilder lists the builder Deployment past its progress
// deadline, its Service at the address the init container dials, and
// its only pod backing off a pull the registry answers NotFound,
// listed as a not-ready endpoint.
func missingTagBuilder(c *cluster) *workload {
	b := c.deployment("shop", "web-builder", missingTagImage, 1)
	setProgress(c, b, corev1.ConditionFalse, "ProgressDeadlineExceeded", 0)
	b.setReady(0)
	c.list(b.objects())
	pod := b.pod(0, "n2", missingTagBackOff())
	service := clusterService(c, "shop", "web-builder", 80)
	service.Spec.ClusterIP = builderAddress
	slice := trafficSlice(c, "web-builder", pod)
	slice.Endpoints[0].Conditions.Ready = boolPtr(false)
	c.list(pod, service, slice)
	return b
}

// missingTagBackOff is the kubelet backing off the pull; its note
// quotes the registry's answer, as current kubelets write it.
func missingTagBackOff() podState {
	return waiting("ImagePullBackOff", "Back-off pulling image \""+
		missingTagImage+"\": ErrImagePull: "+missingTagError)
}

// missingTagPull is the kubelet retrying the builder's pull every five
// minutes: ErrImagePull and its Failed event, then the back-off.
type missingTagPull struct {
	c     *cluster
	b     *workload
	next  time.Time
	tries int32
}

// wait moves the clock on by d, retrying the pull when it is due.
func (p *missingTagPull) wait(d time.Duration) {
	end := p.c.now.Add(d)
	for !p.next.After(end) {
		p.c.now = p.next
		p.tries++
		pod := p.b.pod(0, "n2", waiting("ErrImagePull", missingTagError))
		p.c.update(pod)
		p.c.warn(p.c.warningEvent(pod, "Pod", "Failed",
			"Failed to pull image \""+missingTagImage+"\": "+
				missingTagError, "kubelet", p.tries))
		p.c.after(5 * time.Second)
		p.c.update(p.b.pod(0, "n2", missingTagBackOff()))
		p.next = p.next.Add(5 * time.Minute)
	}
	if p.c.now.Before(end) {
		p.c.now = end
	}
}
