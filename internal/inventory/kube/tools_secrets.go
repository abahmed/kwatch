package kube

import "github.com/abahmed/kwatch/internal/inventory"

// Tools that make Secrets. A pod that cannot start for want of a Secret
// one of them should make is explained by that object's failure.

// certManager issues TLS certificates into the Secret a Certificate
// names (spec.secretName) with the issuer it names (spec.issuerRef:
// name, kind "Issuer" by default or "ClusterIssuer", group
// "cert-manager.io" by default).
var certManager = Tool{
	Name: "cert-manager", Group: "cert-manager.io",
	Products: []Product{{Kind: "certificate", Makes: KindSecret,
		Name: []string{"secretName"}}},
	// The official chart labels its controller, cainjector and webhook
	// pods app.kubernetes.io/name cert-manager, cainjector and webhook,
	// component controller, cainjector and webhook, and instance with
	// the release name. Only the controller reconciles Certificates:
	// the cainjector injects CA bundles into webhooks and CRDs.
	Controllers: []string{"cert-manager"},
	Components:  []string{"controller", "cert-manager"},
	Uses: []Use{{Kind: "certificate",
		Name:    []string{"issuerRef", "name"},
		KindAt:  []string{"issuerRef", "kind"},
		GroupAt: []string{"issuerRef", "group"},
		Default: "issuer", Targets: []inventory.Kind{
			"issuer", "clusterissuer"}}},
}

// externalSecrets copies values from an outside store into the Secret an
// ExternalSecret names (spec.target.name, by default its own name). The
// store is spec.secretStoreRef: name, and kind "SecretStore" by default
// or "ClusterSecretStore".
var externalSecrets = Tool{
	Name: "External Secrets Operator", Group: "external-secrets.io",
	Products: []Product{{Kind: "externalsecret", Makes: KindSecret,
		Name: []string{"target", "name"}}},
	// The official chart labels the controller pods
	// app.kubernetes.io/name external-secrets.
	Controllers: []string{"external-secrets"},
	Uses: []Use{{Kind: "externalsecret",
		Name:    []string{"secretStoreRef", "name"},
		KindAt:  []string{"secretStoreRef", "kind"},
		Default: "secretstore", Targets: []inventory.Kind{
			"secretstore", "clustersecretstore"}}},
}

// vaultSecrets is the Vault Secrets Operator: each of its secret kinds
// writes the Secret spec.destination.name names.
var vaultSecrets = Tool{
	Name: "Vault Secrets Operator", Group: "secrets.hashicorp.com",
	Products: []Product{
		{Kind: "vaultstaticsecret", Makes: KindSecret,
			Name: []string{"destination", "name"}},
		{Kind: "vaultdynamicsecret", Makes: KindSecret,
			Name: []string{"destination", "name"}},
		{Kind: "vaultpkisecret", Makes: KindSecret,
			Name: []string{"destination", "name"}},
	},
}

// sealedSecrets decrypts a SealedSecret into the Secret of the same name.
var sealedSecrets = Tool{
	Name: "Sealed Secrets", Group: "bitnami.com",
	Products: []Product{{Kind: "sealedsecret", Makes: KindSecret}},
}

// tofuController is the Flux Terraform/OpenTofu controller: a Terraform
// object writes its outputs to the Secret
// spec.writeOutputsToSecret.name, only when it names one.
var tofuController = Tool{
	Name: "tofu-controller", Group: "infra.contrib.fluxcd.io",
	Products: []Product{{Kind: "terraform", Makes: KindSecret,
		Name:         []string{"writeOutputsToSecret", "name"},
		NameRequired: true}},
}

// crossplane: a managed resource (and a composite resource or claim of
// the legacy kind) writes its connection details to the Secret
// spec.writeConnectionSecretToRef names, in spec.writeConnectionSecretToRef
// .namespace (a cluster-scoped one) or its own namespace (a namespaced
// one, which names only the Secret). Its kinds live in the API group of
// each provider, so the product matches any group: the spec path is the
// convention, and the object that has it only produces a Secret when it
// names one. Its Ready and Synced conditions (ConditionRules) say why it
// cannot write it.
var crossplane = Tool{
	Name: "Crossplane", Group: "pkg.crossplane.io",
	Products: []Product{{Anywhere: true, Makes: KindSecret,
		Name:         []string{"writeConnectionSecretToRef", "name"},
		NamespaceAt:  []string{"writeConnectionSecretToRef", "namespace"},
		NameRequired: true}},
}
