package kube

import "github.com/abahmed/kwatch/internal/inventory"

// Tools that cause failures on purpose. What they say about the objects
// they act on explains those objects' failures (tools_targets.go).

// chaosMesh injects faults into the pods its experiments select. The
// status of an experiment lists, in status.experiment.containerRecords,
// one record per target: its id is "namespace/pod" or
// "namespace/pod/container" and its phase "Injected" while the fault is
// in place. Only the kinds that select pods and containers are listed;
// the ones that act on cloud machines name no pod.
var chaosMesh = Tool{
	Name: "Chaos Mesh", Group: "chaos-mesh.org",
	Targets: []Target{{
		Kinds: []inventory.Kind{"podchaos", "networkchaos", "stresschaos",
			"iochaos", "httpchaos", "timechaos", "kernelchaos",
			"jvmchaos", "blockchaos"},
		On:   KindPod,
		List: []string{"experiment", "containerRecords"}, IDAt: "id",
		PhaseAt: "phase", Phase: "Injected",
		Words: "chaos experiment",
	}},
}

// systemUpgrade is Rancher's system-upgrade-controller. A Plan lists in
// status.applying the nodes it is upgrading now, by hostname; the plan's
// own spec cordons and drains them.
var systemUpgrade = Tool{
	Name: "system-upgrade-controller", Group: "upgrade.cattle.io",
	Targets: []Target{{
		Kinds: []inventory.Kind{"plan"}, On: KindNode,
		List:  []string{"applying"},
		Words: "upgrade plan",
	}},
}
