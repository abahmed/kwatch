package scenarios

import (
	corev1 "k8s.io/api/core/v1"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Planted failures: two Deployments crash-loop and one cannot pull its
// image, and a node stops reporting under six pods. One crash loop and
// the node pods are there from the start; the others begin while the
// cluster is busy, so detection is tested after the model is full and
// while the engine is under load.
const (
	scalePlantNode = "n-plant"
	// scalePlantPods is how many pods run on the node that fails.
	scalePlantPods = 6
	// The late failures begin at these looks of the churn.
	scalePullLook  = 60
	scaleCrashLook = 120
	scaleNodeLook  = 150
)

func (g *scaleGen) plantRoot(kind inventory.Kind, namespace, name string) {
	g.plants = append(g.plants, inventory.CoreID(kind, namespace, name))
}

// plantFromStart lists a crash-looping Deployment and the Deployment
// that runs on the node that fails later.
func (g *scaleGen) plantFromStart() {
	crash := g.c.deployment(scalePlantNS, "crash-a",
		"registry.example.com/crash-a:1", 3)
	crash.setReady(0)
	d, rs := crash.objects()
	g.list(d, rs)
	for r := range 3 {
		g.list(crash.pod(r, g.nodeName(r), crashLoop(1, "Error",
			"panic: boom", 5)))
	}
	g.plantRoot(kube.KindDeployment, scalePlantNS, "crash-a")

	app := g.c.deployment(scalePlantNS, "node-app",
		"registry.example.com/node-app:1", scalePlantPods)
	d, rs = app.objects()
	g.list(d, rs)
	for r := range scalePlantPods {
		g.list(app.pod(r, scalePlantNode))
	}
	g.plantRoot(kube.KindNode, "", scalePlantNode)
	g.nodeApp = app
}

// planLate schedules the failures that begin during the churn.
func (g *scaleGen) planLate(looks int) {
	if looks <= scaleNodeLook {
		return
	}
	g.at(scalePullLook, g.plantPull)
	g.at(scaleCrashLook, g.plantCrash)
	g.at(scaleNodeLook, g.plantNodeDown)
}

func (g *scaleGen) plantPull() {
	w := g.c.deployment(scalePlantNS, "pull-a",
		"registry.example.com/missing:9", 2)
	w.setReady(0)
	d, rs := w.objects()
	g.c.create(d, rs)
	for r := range 2 {
		g.c.create(w.pod(r, g.nodeName(r+3), waiting("ImagePullBackOff",
			"Back-off pulling image \"registry.example.com/missing:9\"")))
	}
	g.plantRoot(kube.KindDeployment, scalePlantNS, "pull-a")
}

func (g *scaleGen) plantCrash() {
	w := g.c.deployment(scalePlantNS, "crash-b",
		"registry.example.com/crash-b:2", 2)
	w.setReady(0)
	d, rs := w.objects()
	g.c.create(d, rs)
	for r := range 2 {
		g.c.create(w.pod(r, g.nodeName(r+5), crashLoop(139, "Error",
			"panic: nil map write", 3)))
	}
	g.plantRoot(kube.KindDeployment, scalePlantNS, "crash-b")
}

// plantNodeDown stops the node reporting; its pods turn not ready.
func (g *scaleGen) plantNodeDown() {
	node := last(g.c, g.c.node(scalePlantNode, "zone-0"))
	setNodeCondition(node, corev1.NodeReady, corev1.ConditionUnknown,
		"NodeStatusUnknown", "Kubelet stopped posting node status.",
		g.c.now)
	g.c.update(node)
	for r := range scalePlantPods {
		g.c.update(g.nodeApp.pod(r, scalePlantNode, notReady))
	}
}
