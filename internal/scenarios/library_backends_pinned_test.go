package scenarios

// backendsPinnedScenarios replay stories that already have a labelled
// scenario and add what its label leaves open: the pods behind a Service,
// the Service itself, the route or the node each are what a tempting
// "its backends are failing" reading blames. Each scenario names the
// cause that outranks the symptom and lists the symptom's entities in
// MustNotBlame, so a change that lets a symptom win fails here.
func backendsPinnedScenarios() []scenario {
	return []scenario{
		pinBackends(bootEndpointsStillDown(),
			"backends-self-cause-not-its-service-or-pods",
			"A Service has no endpoints because its own pods crash on "+
				"their own fault: the Deployment is the root, not the "+
				"Service or the pods that back it.",
			"service/shop/api", "pod/shop/api-4dffe2cd-a",
			"pod/shop/api-4dffe2cd-b"),
		pinBackends(livenessCascade(),
			"backends-called-service-cause-not-its-pod",
			"Callers fail on a Service whose pod is the real fault: the "+
				"callee's Deployment is the root, not its pod or the "+
				"Service.",
			"pod/shop/db-4f3043ec-a"),
		pinBackends(postgresChainToIngress(),
			"backends-memory-limit-cause-not-its-pods",
			"A database is OOM-killed at a limit set too low and its "+
				"callers fail behind it: the database's Deployment is "+
				"the root, not any pod behind a Service.",
			"pod/shop/postgres-6547a4d5-a", "pod/shop/api-d684f19b-a",
			"pod/shop/api-d684f19b-b"),
		pinBackends(serviceBackendsCrash(),
			"backends-rollout-cause-not-its-pods",
			"A rollout's new pods crash and the Service loses its "+
				"endpoints: the Deployment is the root, not the pods.",
			"pod/shop/service-b-3d2f0b57-a",
			"pod/shop/service-b-3d2f0b57-b"),
		pinBackends(drainBesideStuckReplacement(),
			"backends-node-removed-cause-not-pods",
			"A removed node leaves replacements Pending and Services "+
				"short of endpoints: the node is the root, not the "+
				"pods that fail to replace its own.",
			"pod/shop/frontend-96b1c6d8-b", "pod/shop/service-h-18f616fb-b",
			"pod/shop/storage-9dec5f4b-b"),
		pinBackends(routeBackendRenamed(),
			"routed-missing-cause-not-the-route-edit",
			"A route edit names a Service nobody created: the missing "+
				"Service is the root, not the route whose own edit "+
				"named it.",
			"httproute.gateway.networking.k8s.io/storefront/api"),
		pinBackends(nodeZoneFailure(),
			"zone-failure-cause-not-either-node",
			"Every node of one zone stops reporting: the zone is the "+
				"root, not either of its nodes alone.",
			"node//b1", "node//b2"),
	}
}

// pinBackends copies a labelled scenario under a new name with entities
// added to its MustNotBlame.
func pinBackends(
	s scenario, name, description string, not ...string,
) scenario {
	s.expect.Name = name
	s.expect.Description = description
	list := append([]string{}, s.expect.MustNotBlame...)
	s.expect.MustNotBlame = append(list, not...)
	return s
}
