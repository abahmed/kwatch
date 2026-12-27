package detectors

import "github.com/abahmed/kwatch/internal/detection"

// Default returns the production detector set, in the order the
// registry evaluates them, with default thresholds. Replay, the scenario
// library and every test harness build their registry from it, so a
// detector added here is detected everywhere.
func Default(opts ...Option) []detection.Detector {
	var set settings
	for _, opt := range opts {
		opt(&set)
	}
	out := append(coreDetectors(set), clusterDetectors()...)
	return append(out, logDetectors()...)
}

// coreDetectors read the model.
func coreDetectors(set settings) []detection.Detector {
	return []detection.Detector{
		Container{},
		InitWait{},
		Generic{},
		NewPod(PodThresholds{}),
		NewNode(0),
		NewWorkload(0),
		Job{},
		HPA{},
		Claim{},
		Volume{},
		Service{},
		Certificate{Window: set.certWindow},
		Missing{},
		Event{},
		Budget{},
		Quota{},
		Attachment{},
		Webhook{},
		NodeUsage{},
		VolumeUsage{},
		Custom{},
		ClusterService{},
		Ingress{},
		GatewayRequests{},
		SlowRequests{},
		EgressPolicy{},
		Schedule{},
		Namespace{},
	}
}

// clusterDetectors watch resource use, risks and the control plane. They
// read the model too.
func clusterDetectors() []detection.Detector {
	return []detection.Detector{
		ContainerResources{},
		PodStorage{},
		NodeHealth{},
		NodeProxy{},
		VersionSkew{},
		ActiveProbe{},
		NodeCommitment{},
		Risk{},
		ImageDrift{},
		Lease{},
		NewHelmRelease(0),
		DeprecatedAPI{},
		APIServerLoad{},
		WebhookCalls{},
		ReleaseWatch{},
	}
}

// logDetectors watch workloads whose pods are all Ready: they read
// sampled container log lines and the traffic the pods receive.
func logDetectors() []detection.Detector {
	return []detection.Detector{
		LogErrors{},
		ServiceAddress{},
		LogServiceMissing{},
		LogCallsFailing{},
		SharedServiceErrors{},
	}
}
