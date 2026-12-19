package kube

import corev1 "k8s.io/api/core/v1"

// trimNode drops from a cached Node the image list it reports
// (status.images): every image cached on the node, with all its names,
// about 85% of a Node object. No reader looks at it: a pod's image is
// read from the pod, and a failed pull from its status and events. A
// node's disk pressure is read from its conditions.
func trimNode(node *corev1.Node) {
	node.Status.Images = nil
}
