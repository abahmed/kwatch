package scenarios

import (
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// toolRefScenarios are tools whose objects name what they depend on by
// a reference that carries no API group (an issuerRef): the group is the
// tool's own. The failing object is the root, not the Secret it should
// have made.
func toolRefScenarios() []scenario {
	return []scenario{
		issuerRefWithoutGroup(), issuerFailingManyCertificates(),
		issuerMissing(),
	}
}

// signFailingIssuer is a ClusterIssuer whose ACME account cannot register.
func signFailingIssuer(c *cluster, name string) *unstructured.Unstructured {
	issuer := g17Obj(c, "cert-manager.io/v1", "ClusterIssuer", "", name,
		map[string]any{})
	clusterCondition(issuer, "Ready", "False", "ErrRegisterACMEAccount",
		"Failed to register ACME account: 429 too many requests", c.now)
	return issuer
}

// refCertificate is a Certificate whose issuerRef names a kind and no
// group, as most manifests write it.
func refCertificate(
	c *cluster, namespace, name, issuer string,
) *unstructured.Unstructured {
	u := certificate(c, namespace, name, issuer, false)
	spec, _ := u.Object["spec"].(map[string]any)
	ref, _ := spec["issuerRef"].(map[string]any)
	delete(ref, "group")
	return u
}

// issuerRefWithoutGroup: the api-service pods wait for the Secret of
// Certificate api-tls, whose issuerRef names ClusterIssuer corp-ca and
// no group. corp-ca cannot register its account, so it is the root. The
// Secret is not missing by itself and the reference is not dangling.
func issuerRefWithoutGroup() scenario {
	return scenario{
		expect: expectation{
			Name: "issuer-ref-without-group-issuer-failing",
			Description: "A Certificate names its ClusterIssuer " +
				"without an API group; the issuer fails and the pods " +
				"that mount the Secret wait.",
			Root: "clusterissuer.cert-manager.io//corp-ca",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"secret/shop/api-tls",
				"certificate.cert-manager.io/shop/api-tls",
				"deployment/shop/api-service", "clusterissuer//corp-ca"},
			Tail: duration(10 * time.Minute),
		},
		build: buildIssuerRefWithoutGroup,
	}
}

func buildIssuerRefWithoutGroup(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	toolController(c, "cert-manager", "cert-manager", "cert-manager")
	c.list(signFailingIssuer(c, "corp-ca"),
		refCertificate(c, "shop", "api-tls", "corp-ca"))
	c.after(10 * time.Minute)
	api := secretWaiters(c, "shop", "api-service", "api-tls")
	secretWaiting(c, api, "api-tls", 12)
}

// issuerFailingManyCertificates: three Certificates of shop name the
// same failing ClusterIssuer, and the pods of two Deployments wait for
// their Secrets. One issuer is the one cause, not a producer per
// Certificate or a missing Secret per Deployment.
func issuerFailingManyCertificates() scenario {
	return scenario{
		expect: expectation{
			Name: "issuer-failing-many-certificates-one-incident",
			Description: "Three Certificates share a ClusterIssuer " +
				"that cannot sign; the pods that mount their Secrets " +
				"wait. One incident, rooted at the issuer.",
			Root: "clusterissuer.cert-manager.io//corp-ca",
			Tier: "notify", MaxMessages: 3,
			MustNotBlame: []string{"secret/shop/api-tls",
				"secret/shop/web-tls", "secret/shop/admin-tls",
				"certificate.cert-manager.io/shop/api-tls",
				"certificate.cert-manager.io/shop/web-tls",
				"deployment/shop/api-service",
				"deployment/shop/web-service"},
			Tail: duration(10 * time.Minute),
		},
		build: buildIssuerFailingMany,
	}
}

func buildIssuerFailingMany(c *cluster) {
	c.list(c.node("n1", "zone-a"))
	toolController(c, "cert-manager", "cert-manager", "cert-manager")
	c.list(signFailingIssuer(c, "corp-ca"),
		certificate(c, "shop", "api-tls", "corp-ca", false),
		certificate(c, "shop", "web-tls", "corp-ca", false),
		certificate(c, "shop", "admin-tls", "corp-ca", false))
	c.after(10 * time.Minute)
	api := secretWaiters(c, "shop", "api-service", "api-tls")
	web := secretWaiters(c, "shop", "web-service", "web-tls")
	for n := int32(1); n <= 12; n++ {
		secretWaiting(c, api, "api-tls", 1)
		secretWaiting(c, web, "web-tls", 1)
	}
}

// issuerMissing: Certificate api-tls names a ClusterIssuer nobody made.
// The Certificate only says that its Secret does not exist yet.
func issuerMissing() scenario {
	return scenario{
		expect: expectation{
			Name: "certificate-names-missing-issuer",
			Description: "A Certificate names a ClusterIssuer that " +
				"does not exist, so its Secret is never made and the " +
				"pods that mount it wait: the missing issuer is the root.",
			Root: "clusterissuer.cert-manager.io//corp-ca",
			Tier: "notify", MaxMessages: 1,
			MustNotBlame: []string{"secret/shop/api-tls",
				"deployment/shop/api-service"},
			Tail: duration(10 * time.Minute),
		},
		build: func(c *cluster) {
			c.list(c.node("n1", "zone-a"))
			toolController(c, "cert-manager", "cert-manager",
				"cert-manager")
			c.list(readyIssuer(c, "other"))
			cert := refCertificate(c, "shop", "api-tls", "corp-ca")
			clusterCondition(cert, "Ready", "False", "DoesNotExist",
				"Issuing certificate as Secret does not exist", c.now)
			c.create(cert)
			api := secretWaiters(c, "shop", "api-service", "api-tls")
			secretWaiting(c, api, "api-tls", 12)
		},
	}
}
