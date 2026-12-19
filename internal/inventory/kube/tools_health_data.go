package kube

// Operators that keep an object's health in one status string rather
// than in conditions. Each lists the values that mean the object fails
// (HealthField); the source of each value set is the operator's API
// types. A kind that reports conditions needs no entry here.

// cloudNativePG is the CloudNativePG operator. status.phase holds a
// sentence from the operator's Phase constants; these are the ones it
// sets when it cannot reconcile the cluster, and phaseReason says why.
// "Waiting for user action" is left out: it can be a pause the user
// asked for.
var cloudNativePG = Tool{
	Name: "CloudNativePG", Group: "postgresql.cnpg.io",
	Health: []HealthField{{
		Kind: "cluster", State: []string{"phase"},
		Message: []string{"phaseReason"},
		Bad: []string{
			"Cluster is unrecoverable and needs manual intervention",
			"Invalid cluster definition",
			"Unable to create required cluster objects",
			"Cluster has incomplete or invalid image catalog",
			"Cluster cannot proceed to reconciliation due to an " +
				"unknown plugin being required",
			"Cluster cannot proceed to reconciliation due to an " +
				"error while interacting with plugins",
			"Cluster cannot execute instance online upgrade due to " +
				"missing architecture binary",
		},
	}},
}

// zalandoPostgres is the Zalando postgres-operator, whose postgresql
// object keeps its sync result in status.PostgresClusterStatus.
var zalandoPostgres = Tool{
	Name: "Postgres Operator", Group: "acid.zalan.do",
	Health: []HealthField{{
		Kind: "postgresql", State: []string{"PostgresClusterStatus"},
		Bad: []string{"CreateFailed", "UpdateFailed", "SyncFailed",
			"Invalid"},
	}},
}

// elasticECK is Elastic Cloud on Kubernetes. Red health means a
// primary shard is unassigned; yellow (a replica is) still serves.
// Phase Invalid is a spec the operator rejects, Stalled a node shutdown
// that cannot go on.
var elasticECK = Tool{
	Name:  "Elastic Cloud on Kubernetes",
	Group: "elasticsearch.k8s.elastic.co",
	Health: []HealthField{
		{Kind: "elasticsearch", State: []string{"health"},
			Bad: []string{"red"}},
		{Kind: "elasticsearch", State: []string{"phase"},
			Bad: []string{"Invalid", "Stalled"}},
	},
}

// kibanaECK is the Kibana kind of the same operator, in its own group.
var kibanaECK = Tool{
	Name:  "Elastic Cloud on Kubernetes (Kibana)",
	Group: "kibana.k8s.elastic.co",
	Health: []HealthField{{Kind: "kibana", State: []string{"health"},
		Bad: []string{"red"}}},
}

// perconaXtraDB and perconaMongo are the Percona operators; both write
// "error" to status.state. The XtraDB one keeps its messages in a list.
var perconaXtraDB = Tool{
	Name: "Percona XtraDB Cluster Operator", Group: "pxc.percona.com",
	Health: []HealthField{{
		Kind: "perconaxtradbcluster", State: []string{"state"},
		Bad: []string{"error"}, Message: []string{"message"},
	}},
}

var perconaMongo = Tool{
	Name:  "Percona Server for MongoDB Operator",
	Group: "psmdb.percona.com",
	Health: []HealthField{{
		Kind: "perconaservermongodb", State: []string{"state"},
		Bad: []string{"error"}, Message: []string{"message"},
	}},
}

// mongoCommunity is the MongoDB Community operator; Pending is a
// deployment on its way up.
var mongoCommunity = Tool{
	Name:  "MongoDB Community Operator",
	Group: "mongodbcommunity.mongodb.com",
	Health: []HealthField{{
		Kind: "mongodbcommunity", State: []string{"phase"},
		Bad: []string{"Failed"}, Message: []string{"message"},
	}},
}
