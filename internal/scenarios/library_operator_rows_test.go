package scenarios

import (
	"time"

	corev1 "k8s.io/api/core/v1"
)

// operatorRowScenarios are failures beside an operator, a tool or a
// release that look like its doing and are not: a sibling component of
// the tool crashes, a release that changed nothing fails, a custom
// resource reports its pods' failure, an old install sits scaled down.
func operatorRowScenarios() []scenario {
	return append([]scenario{
		cainjectorBesideCertificate("cert-manager-cainjector-crashes-"+
			"certificate-refused", true),
		cainjectorBesideCertificate("cert-manager-cainjector-crashes-"+
			"certificate-pending", false),
		fluxNotifierBesideChart(),
		helmHookFailsBesideOwnOOM(),
		operatorCRReportsCrashingPods(),
		operatorCRReportsMissingSecret(),
		finalizerOldInstallScaledDown(),
	}, operatorWorkloadScenarios()...)
}

// cainjectorBesideCertificate: cert-manager's controller runs fine. Its
// cainjector, which injects CA bundles into webhooks and reconciles no
// Certificate, runs out of memory. Certificate api-tls fails on its own
// (refused: the ACME server rate-limits the order) or is only pending,
// and the pods that mount its Secret wait. The cainjector is not why.
func cainjectorBesideCertificate(name string, refused bool) scenario {
	return scenario{
		expect: expectation{
			Name: name,
			Description: "The cert-manager cainjector runs out of " +
				"memory while the controller runs; a Certificate " +
				"fails on its own and the pods that mount its Secret " +
				"wait.",
			Root: "certificate.cert-manager.io/shop/api-tls",
			Tier: "notify", MaxMessages: 4,
			MustNotBlame: []string{
				"deployment/cert-manager/cert-manager-cainjector"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) { buildCainjector(c, refused) },
	}
}

func buildCainjector(c *cluster, refused bool) {
	c.list(c.node("n1", "zone-a"))
	toolController(c, "cert-manager", "cert-manager", "cert-manager")
	inj := toolController(c, "cert-manager", "cert-manager-cainjector",
		"cainjector")
	c.list(readyIssuer(c, "corp-ca"))
	c.after(10 * time.Minute)
	api := secretWaiters(c, "shop", "api", "api-tls")
	cert := certificate(c, "shop", "api-tls", "corp-ca", false)
	if refused {
		clusterCondition(cert, "Ready", "False", "Failed",
			"The certificate request has failed to complete and "+
				"will be retried: order is in \"errored\" state: 429 "+
				"urn:ietf:params:acme:error:rateLimited: too many "+
				"certificates already issued for exact set of domains",
			c.now)
	}
	c.list(cert)
	for n := int32(1); n <= 12; n++ {
		c.update(inj.pod(0, "n1", crashLoop(137, "OOMKilled", "", n)))
		inj.setReady(0)
		c.update(inj.objects())
		secretWaiting(c, api, "api-tls", 1)
	}
}

// fluxNotifierBesideChart: the Flux chart scenario, but the cluster also
// runs Flux's source and helm controllers (healthy) and its notification
// controller, which crash-loops: it only forwards events to chat. The
// HelmChart's missing version is still the cause; the notification
// controller reconciles no HelmChart and no HelmRelease.
func fluxNotifierBesideChart() scenario {
	s := fluxChartVersionMissing()
	s.expect.Name = "flux-notification-controller-crashes-beside-chart"
	s.expect.Description = "Flux's notification controller crash-loops " +
		"while a HelmChart fails on a chart version that does not exist."
	s.expect.MaxMessages = 3
	// The notifier's crash is a problem of its own, apart from the chart.
	s.expect.OtherRoots = []string{
		"deployment/flux-system/notification-controller"}
	inner := s.build
	s.build = func(c *cluster) {
		flux := func(name string) *workload {
			w := c.deployment("flux-system", name,
				"registry.example.com/fluxcd/"+name+":v1.4.0", 1)
			w.deployment.Spec.Template.Labels["app.kubernetes.io/part-of"] =
				"flux"
			c.list(w.objects())
			c.list(w.pod(0, "n1"))
			return w
		}
		flux("source-controller")
		flux("helm-controller")
		notifier := flux("notification-controller")
		inner(c)
		for n := int32(1); n <= 10; n++ {
			c.update(notifier.pod(0, "n1", crashLoop(1, "Error",
				"failed to start manager: open /etc/chat/token: no such "+
					"file or directory", n)))
			notifier.setReady(0)
			c.update(notifier.objects())
			c.after(time.Minute)
		}
	}
	return s
}

// helmHookFailsBesideOwnOOM: revision 12 of release service-b fails on a
// pre-upgrade hook and never touches the Deployment: its pod template and
// image are unchanged. Four minutes later service-b's existing pod starts
// running out of memory. The release did nothing to the pod; the failed
// release and the crash are two problems.
func helmHookFailsBesideOwnOOM() scenario {
	return scenario{
		expect: expectation{
			Name: "helm-hook-fails-beside-own-oom",
			Description: "A Helm upgrade fails on a hook without " +
				"changing the Deployment; minutes later the unchanged " +
				"pod runs out of memory.",
			Root:       "helmrelease/shop/service-b",
			OtherRoots: []string{"deployment/shop/service-b"},
			Tier:       "notify", MaxMessages: 4,
			Tail: duration(20 * time.Minute),
		},
		build: func(c *cluster) {
			w := helmWorkload(c, "service-b")
			c.after(2 * time.Minute)
			helmRevisionsAt(c, "shop", "service-b", c.now, c.now,
				upgradeTo("failed")...)
			c.after(4 * time.Minute)
			for n := int32(1); n <= 6; n++ {
				c.update(w.pod(0, "n1", crashLoop(137, "OOMKilled", "", n)))
				w.setReady(0)
				c.update(w.objects())
				c.after(time.Minute)
			}
		},
	}
}

// operatorCRReportsCrashingPods: the brokers of a StatefulSet a
// KafkaCluster owns crash on their own, on a corrupt index on disk. Three
// minutes later the operator marks the KafkaCluster Ready=False because
// its brokers are not ready: the condition reports its pods, it is not
// their cause. Nothing kwatch sees explains the corrupt index, so no
// cause is stated.
func operatorCRReportsCrashingPods() scenario {
	return scenario{
		expect: expectation{
			Name: "operator-cr-not-ready-after-pods-crash",
			Description: "The brokers a custom resource owns crash on a " +
				"corrupt index; minutes later the resource reports " +
				"its brokers not ready.",
			Root: rootUnknown,
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{kafkaRoot,
				"statefulset/data/events-kafka"},
		},
		build: buildCRReportsCrashingPods,
	}
}

func buildCRReportsCrashingPods(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	op := c.deployment("kafka-system", "kafka-operator",
		"registry.example.com/kafka-operator:1.4", 1)
	c.list(op.objects())
	c.list(op.pod(0, "n1"))
	cr := operatorKafka(c, "True", "Reconciled", "")
	sts := operatorStatefulSet(c, cr)
	c.list(cr, sts)
	c.list(operatorBroker(c, sts, 0, "n1"), operatorBroker(c, sts, 1, "n2"))
	c.after(time.Minute)
	crash := "ERROR Fatal error during KafkaServer startup. Prepare to " +
		"shutdown: java.lang.IllegalStateException: Corrupt index " +
		"found, index file (/var/lib/kafka/data/orders-0/" +
		"00000000000000000000.index)"
	for restarts := int32(1); restarts <= 8; restarts++ {
		c.update(operatorBroker(c, sts, 0, "n1",
			crashLoop(1, "Error", crash, restarts)),
			operatorBroker(c, sts, 1, "n2",
				crashLoop(1, "Error", crash, restarts)))
		if restarts == 4 {
			c.update(operatorKafka(c, "False", "BrokersNotReady",
				"2 of 2 brokers are not ready"))
		}
		c.after(45 * time.Second)
	}
	c.after(5 * time.Minute)
}

// operatorCRReportsMissingSecret: the brokers cannot start because the
// Secret they read was deleted; three minutes later the operator marks
// its KafkaCluster not ready because its brokers are not ready. The
// missing Secret is the cause of the brokers' failure; the resource
// only reports it, so its condition is told with the Secret's failure
// and its own setup is not blamed.
func operatorCRReportsMissingSecret() scenario {
	return scenario{
		expect: expectation{
			Name: "operator-cr-not-ready-after-secret-missing",
			Description: "The brokers a custom resource owns cannot " +
				"start without a deleted Secret; minutes later the " +
				"resource reports its brokers not ready.",
			Root: "secret/data/kafka-jaas",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{kafkaRoot,
				"statefulset/data/events-kafka"},
		},
		build: buildCRReportsMissingSecret,
	}
}

func buildCRReportsMissingSecret(c *cluster) {
	c.list(c.node("n1", "zone-a"), c.node("n2", "zone-a"))
	cr := operatorKafka(c, "True", "Reconciled", "")
	sts := operatorStatefulSet(c, cr)
	sts.Spec.Template.Spec.Containers[0].EnvFrom = []corev1.EnvFromSource{{
		SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.
			LocalObjectReference{Name: c.n("kafka-jaas")}}}}
	c.list(cr, sts)
	c.list(operatorBroker(c, sts, 0, "n1"), operatorBroker(c, sts, 1, "n2"))
	c.after(time.Minute)
	msg := "secret \"" + c.n("kafka-jaas") + "\" not found"
	for n := 1; n <= 8; n++ {
		c.update(operatorBroker(c, sts, 0, "n1",
			waiting("CreateContainerConfigError", msg)),
			operatorBroker(c, sts, 1, "n2",
				waiting("CreateContainerConfigError", msg)))
		if n == 4 {
			c.update(operatorKafka(c, "False", "BrokersNotReady",
				"2 of 2 brokers are not ready"))
		}
		c.after(45 * time.Second)
	}
	c.after(5 * time.Minute)
}

// finalizerOldInstallScaledDown: the widget operator was moved to a new
// namespace (widgets) and runs there; the old install in widget-system
// was scaled to zero and left behind. Six objects stay stuck deleting.
// The scaled-down install is not why: a controller that handles the
// finalizer runs, so kwatch cannot say the handler is down.
func finalizerOldInstallScaledDown() scenario {
	return scenario{
		expect: expectation{
			Name: "finalizer-old-install-scaled-down-new-runs",
			Description: "Six objects have been stuck deleting for ten " +
				"days; an old install of their controller is scaled " +
				"to zero while the new one runs.",
			Root: "finalizer/widget-system/" + widgetFinalizer,
			Tier: "digest", MaxMessages: 2,
			Tail: duration(3 * time.Hour),
			MustNotBlame: []string{
				"deployment/widget-system/widget-controller"},
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			c.list(finalizerController(c, 0).objects())
			now := c.deployment("widgets", "widget-operator",
				"registry.example.com/widget-controller:1.3", 1)
			now.deployment.Spec.Template.Labels[controllerGroup+
				"/controller-namespace"] = c.n("widgets")
			c.list(now.objects())
			c.list(now.pod(0, "n1"))
			c.list(leftovers(c, leftoverAge)...)
		},
	}
}
