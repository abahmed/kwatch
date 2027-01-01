package scenarios

import (
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// operatorWorkloadScenarios are custom resources whose condition only
// reports that the workload they own is unavailable (the workload's pods
// fail first, for their own reason, and the operator gives up waiting
// for it), and a tool whose older install runs all its controllers in
// one workload.
func operatorWorkloadScenarios() []scenario {
	return []scenario{
		operatorCRWaitsForStatefulSet(),
		operatorCRWaitsForStatefulSetSecret(),
		kyvernoSingleDeploymentDown(),
	}
}

// operatorCRWaitsForStatefulSet: the brokers of the StatefulSet a
// KafkaCluster owns crash on a corrupt index, and the StatefulSet has no
// ready replica. Six minutes later the operator gives up waiting for the
// StatefulSet and marks the KafkaCluster Ready=False. The condition
// reports the StatefulSet, it is not its cause. Nothing kwatch sees
// explains the corrupt index, so no cause is stated.
func operatorCRWaitsForStatefulSet() scenario {
	return scenario{
		expect: expectation{
			Name: "operator-cr-times-out-on-unavailable-statefulset",
			Description: "The brokers a custom resource owns crash on a " +
				"corrupt index and its StatefulSet has no ready " +
				"replica; the operator then stops waiting for it.",
			Root: rootUnknown,
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{kafkaRoot,
				"statefulset/data/events-kafka"},
		},
		build: func(c *cluster) {
			crash := "ERROR Fatal error during KafkaServer startup. " +
				"Prepare to shutdown: java.lang.IllegalStateException: " +
				"Corrupt index found, index file (/var/lib/kafka/data/" +
				"orders-0/00000000000000000000.index)"
			buildCRWaitsForStatefulSet(c, nil, func(n int32) podState {
				return crashLoop(1, "Error", crash, n)
			})
		},
	}
}

// operatorCRWaitsForStatefulSetSecret: the same, but the brokers cannot
// start because the Secret they read was deleted. The missing Secret is
// the cause; the resource that gives up waiting is not.
func operatorCRWaitsForStatefulSetSecret() scenario {
	return scenario{
		expect: expectation{
			Name: "operator-cr-times-out-on-statefulset-secret-missing",
			Description: "The brokers a custom resource owns cannot " +
				"start without a deleted Secret and its StatefulSet " +
				"has no ready replica; the operator then stops " +
				"waiting for it.",
			Root: "secret/data/kafka-jaas",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{kafkaRoot,
				"statefulset/data/events-kafka"},
		},
		build: func(c *cluster) {
			env := []corev1.EnvFromSource{{SecretRef: &corev1.
				SecretEnvSource{LocalObjectReference: corev1.
				LocalObjectReference{Name: c.n("kafka-jaas")}}}}
			msg := "secret \"" + c.n("kafka-jaas") + "\" not found"
			buildCRWaitsForStatefulSet(c, env, func(int32) podState {
				return waiting("CreateContainerConfigError", msg)
			})
		},
	}
}

// buildCRWaitsForStatefulSet runs the KafkaCluster, its StatefulSet and
// two brokers; the brokers then fail as state says and the StatefulSet
// has no ready replica. Six minutes later the operator marks the
// resource Ready=False: it stopped waiting for the StatefulSet.
func buildCRWaitsForStatefulSet(
	c *cluster, env []corev1.EnvFromSource, state func(int32) podState,
) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	op := c.deployment("kafka-system", "kafka-operator",
		"registry.example.com/kafka-operator:1.4", 1)
	c.list(op.objects())
	c.list(op.pod(0, "n1"))
	cr := operatorKafka(c, "True", "Reconciled", "")
	sts := operatorStatefulSet(c, cr)
	sts.Spec.Template.Spec.Containers[0].EnvFrom = env
	c.list(cr, sts)
	c.list(operatorBroker(c, sts, 0, "n1"), operatorBroker(c, sts, 1, "n2"))
	c.after(3 * time.Minute)
	timeout := "Exceeded timeout of 300000ms while waiting for " +
		"StatefulSet resource " + sts.Name + " in namespace " +
		sts.Namespace + " to be ready"
	for n := int32(1); n <= 14; n++ {
		c.update(operatorBroker(c, sts, 0, "n1", state(n)),
			operatorBroker(c, sts, 1, "n2", state(n)))
		if n == 1 {
			c.update(unreadyStatefulSet(sts))
		}
		if n == 9 {
			c.update(operatorKafka(c, "False", "TimeoutException",
				timeout))
		}
		c.after(45 * time.Second)
	}
	c.after(5 * time.Minute)
}

// unreadyStatefulSet is sts with no ready replica.
func unreadyStatefulSet(sts *appsv1.StatefulSet) *appsv1.StatefulSet {
	out := sts.DeepCopy()
	out.Status.ReadyReplicas, out.Status.AvailableReplicas = 0, 0
	return out
}

// kyvernoSingleDeploymentDown: an older Kyverno install runs every
// controller in one Deployment, kyverno, labelled for the project alone.
// It crash-loops; two ClusterPolicies are edited and never observed. The
// Deployment is the root: it is the controller of every Kyverno kind,
// not the policies' own edits.
func kyvernoSingleDeploymentDown() scenario {
	return scenario{
		expect: expectation{
			Name: "kyverno-single-deployment-down-policies-stuck",
			Description: "The one Deployment of an older Kyverno " +
				"install crash-loops; the ClusterPolicies edited " +
				"meanwhile are never observed.",
			Root: "deployment/kyverno/kyverno", Tier: "notify",
			MaxMessages: 2,
			MustNotBlame: []string{
				"clusterpolicy.kyverno.io//require-team",
				"clusterpolicy.kyverno.io//disallow-latest"},
		},
		build: buildKyvernoSingleDeploymentDown,
	}
}

func buildKyvernoSingleDeploymentDown(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	w := c.deployment("kyverno", "kyverno",
		"registry.example.com/kyverno:v1.8.5", 1)
	for _, key := range []string{"app.kubernetes.io/part-of",
		"app.kubernetes.io/name", "app.kubernetes.io/component"} {
		w.deployment.Spec.Template.Labels[key] = c.n("kyverno")
	}
	c.list(w.objects())
	c.list(w.pod(0, "n1"))
	names := []string{"require-team", "disallow-latest"}
	for _, name := range names {
		c.list(kyvernoPolicy(c, name, 3))
	}
	c.after(time.Minute)
	crash := "panic: runtime error: invalid memory address or nil " +
		"pointer dereference"
	for restarts := int32(1); restarts <= 6; restarts++ {
		c.update(w.pod(0, "n1", crashLoop(2, "Error", crash, restarts)))
		w.setReady(0)
		c.update(w.objects())
		if restarts == 2 {
			for _, name := range names {
				c.update(kyvernoPolicy(c, name, 4))
			}
		}
		c.after(45 * time.Second)
	}
	c.after(5 * time.Minute)
}

// kyvernoPolicy is a ClusterPolicy at generation, observed at
// generation 3.
func kyvernoPolicy(
	c *cluster, name string, generation int64,
) *unstructured.Unstructured {
	u := toolObject(c, "kyverno.io/v1", "ClusterPolicy", name)
	u.SetGeneration(generation)
	_ = unstructured.SetNestedField(u.Object, int64(3), "status",
		"observedGeneration")
	clusterCondition(u, "Ready", "True", "Succeeded", "",
		c.start.Add(-time.Hour))
	return u
}
