package kube

import "github.com/abahmed/kwatch/internal/inventory"

// argoRollouts is Argo Rollouts. Its group is Argo CD's, so it is told
// from it by its resource (see Tool.Resource). A Rollout is Degraded
// for unavailable pods, a bad spec or an aborted update.
var argoRollouts = Tool{
	Name: "Argo Rollouts", Group: "argoproj.io", Resource: "rollouts",
	// The official manifests and chart label the controller
	// app.kubernetes.io/name argo-rollouts.
	Controllers: []string{"argo-rollouts"},
	Controls:    []inventory.Kind{"rollout", "analysisrun", "experiment"},
	Health: []HealthField{{
		Kind: "rollout", State: []string{"phase"},
		Bad: []string{"Degraded"}, Message: []string{"message"},
	}, {
		// The analysis that aborts a Rollout says which metric failed.
		Kind: "analysisrun", State: []string{"phase"},
		Bad: []string{"Failed", "Error"}, Message: []string{"message"},
	}},
}

// flagger is Flagger, whose canary ends in Failed when its analysis
// fails and the release is rolled back.
var flagger = Tool{
	Name: "Flagger", Group: "flagger.app",
	Health: []HealthField{{
		Kind: "canary", State: []string{"phase"}, Bad: []string{"Failed"},
	}},
}

// contour is Contour. An invalid HTTPProxy is not served; an orphaned
// one has no root yet and is left out.
var contour = Tool{
	Name: "Contour", Group: "projectcontour.io",
	Health: []HealthField{{
		Kind: "httpproxy", State: []string{"currentStatus"},
		Bad: []string{"invalid"}, Message: []string{"description"},
	}},
}

// longhorn is Longhorn. A faulted volume lost all its replicas; a
// degraded one lost some and still serves, so it is left out.
var longhorn = Tool{
	Name: "Longhorn", Group: "longhorn.io",
	Health: []HealthField{{
		Kind: "volume", State: []string{"robustness"},
		Bad: []string{"faulted"},
	}},
}

// rook is Rook. HEALTH_ERR is Ceph's own word for a cluster that
// cannot serve some data; HEALTH_WARN is routine and left out.
var rook = Tool{
	Name: "Rook Ceph", Group: "ceph.rook.io",
	Health: []HealthField{
		{Kind: "cephcluster", State: []string{"ceph", "health"},
			Bad: []string{"HEALTH_ERR"}, Message: []string{"message"}},
		{Kind: "cephcluster", State: []string{"state"},
			Bad: []string{"Error"}, Message: []string{"message"}},
	},
}
