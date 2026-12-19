package kube

// Operators that manage cloud resources from Kubernetes objects. They
// share one shape: each object has a Ready condition (see
// ConditionRules) and its reason says why not, so they need no table
// of their own for that. What they make in the cluster is data here.

// ackExports is AWS Controllers for Kubernetes' FieldExport, which
// copies a field of an AWS resource into the Secret or ConfigMap
// spec.to names, in spec.to.namespace or its own.
var ackExports = Tool{
	Name: "AWS Controllers for Kubernetes", Group: "services.k8s.aws",
	Products: []Product{{Kind: "fieldexport",
		Name:        []string{"to", "name"},
		MakesAt:     []string{"to", "kind"},
		NamespaceAt: []string{"to", "namespace"}}},
}

// configConnector is Google's Config Connector. The controller of an
// IAMServiceAccountKey writes the key into a Secret of the object's
// own name and namespace, unless the object says not to (annotation
// cnrm.cloud.google.com/create-gsa-key-secret: "false").
var configConnector = Tool{
	Name: "Config Connector", Group: "iam.cnrm.cloud.google.com",
	Products: []Product{{Kind: "iamserviceaccountkey",
		Makes: KindSecret}},
}
