package architecture

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rbac"
)

// customStatusGroups are granted for custom resource status enrichment.
// The dynamic source discovers them at runtime, so they are not part of
// the static access list.
var customStatusGroups = map[string]bool{
	"snapshot.storage.k8s.io":   true,
	"gateway.networking.k8s.io": true,
}

// grant is one permission a manifest gives. name is set when the rule
// is limited with resourceNames; empty means every object.
type grant struct {
	namespace, group, resource, url, verb, name string
}

func manifestGrants(
	t *testing.T, documents []unstructured.Unstructured, installNS string,
) map[grant]bool {
	t.Helper()
	grants := map[grant]bool{}
	for _, doc := range documents {
		namespace := ""
		switch doc.GetKind() {
		case "ClusterRole":
		case "Role":
			namespace = doc.GetNamespace()
			if namespace == "" {
				namespace = installNS
			}
		default:
			continue
		}
		rules, _, _ := unstructured.NestedSlice(doc.Object, "rules")
		for _, raw := range rules {
			rule := raw.(map[string]interface{})
			verbs, _, _ := unstructured.NestedStringSlice(rule, "verbs")
			groups, _, _ := unstructured.NestedStringSlice(rule, "apiGroups")
			resources, _, _ := unstructured.NestedStringSlice(rule,
				"resources")
			urls, _, _ := unstructured.NestedStringSlice(rule,
				"nonResourceURLs")
			names, _, _ := unstructured.NestedStringSlice(rule,
				"resourceNames")
			if len(names) == 0 {
				names = []string{""}
			}
			for _, verb := range verbs {
				for _, url := range urls {
					grants[grant{url: url, verb: verb}] = true
				}
				for _, group := range groups {
					for _, resource := range resources {
						for _, name := range names {
							grants[grant{namespace, group, resource, "",
								verb, name}] = true
						}
					}
				}
			}
		}
	}
	return grants
}

func granted(grants map[grant]bool, access kube.Access) bool {
	if access.NonResourceURL != "" {
		return grants[grant{url: access.NonResourceURL, verb: access.Verb}]
	}
	for _, ns := range []string{"", access.Namespace} {
		for _, group := range []string{access.Resource.Group, "*"} {
			for _, resource := range []string{access.Resource.Name, "*"} {
				for _, name := range []string{"", access.Name} {
					if grants[grant{ns, group, resource, "",
						access.Verb, name}] {
						return true
					}
				}
			}
		}
	}
	return false
}

func assertGrantsCoverChecks(
	t *testing.T, grants map[grant]bool, installNS, lease string,
) {
	t.Helper()
	checks := rbac.Checks(installNS, lease, true)
	// The license Role exists only where a key is configured; when it is
	// there it must cover what the audit checks for it.
	if hasLicenseGrant(grants, installNS) {
		checks = append(checks,
			rbac.LicenseChecks(installNS, licenseInstanceSecret)...)
	}
	for _, access := range checks {
		if !granted(grants, access) {
			t.Errorf("manifest does not grant %+v", access)
		}
	}
}

// replicaCASecret holds the CA the replicas prove themselves with; the
// manifests ship it empty and kwatch only reads and updates it.
const replicaCASecret = "kwatch-replica-ca"

// replicaGrants are the grants of the replica Roles for the StatefulSet
// among documents: get on it, patch and delete on its ordinals, delete on
// their claims and get and update on the replica CA, all by name.
func replicaGrants(
	t *testing.T, documents []unstructured.Unstructured, installNS string,
) map[grant]bool {
	t.Helper()
	set := findManifestKind(t, documents, "StatefulSet").GetName()
	out := map[grant]bool{}
	for _, a := range rbac.ReplicaChecks(installNS, set, true) {
		out[grant{a.Namespace, a.Resource.Group, a.Resource.Name, "",
			a.Verb, a.Name}] = true
	}
	for _, verb := range []string{"get", "update"} {
		out[grant{installNS, "", "secrets", "", verb,
			replicaCASecret}] = true
	}
	return out
}

// assertReplicaGrants checks that the manifest grants every replica
// permission the default values turn on.
func assertReplicaGrants(
	t *testing.T, grants, replica map[grant]bool,
) {
	t.Helper()
	for g := range replica {
		if !grants[g] {
			t.Errorf("manifest does not grant the replica %+v", g)
		}
	}
}

// licenseInstanceSecret is the one Secret kwatch writes: its license
// instance key.
const licenseInstanceSecret = "kwatch-license-instance"

// licenseGrant is a permission on kwatch's own license instance Secret in
// its namespace. Only get and update, both limited to that name: the
// manifests ship the Secret, so there is no create.
func licenseGrant(g grant, installNS string) bool {
	if g.group != "" || g.resource != "secrets" ||
		g.namespace != installNS {
		return false
	}
	switch g.verb {
	case "get", "update":
		return g.name == licenseInstanceSecret
	}
	return false
}

// digestKeySecret is the Secret holding the HMAC key of the Secret and
// ConfigMap digests, which kwatch also reads and updates by name.
const digestKeySecret = "kwatch-digest-key"

// stateKeySecret holds the optional state encryption key, with the same
// grant: get and update on that one name.
const stateKeySecret = "kwatch-state-key"

// keySecretGrant is a permission on one of the key Secrets kwatch keeps:
// the digest key, the state key and the replica CA. Get and update on
// those names only, never create.
func keySecretGrant(g grant, installNS string) bool {
	switch g.name {
	case digestKeySecret, stateKeySecret, replicaCASecret:
	default:
		return false
	}
	return g.group == "" && g.resource == "secrets" &&
		g.namespace == installNS &&
		(g.verb == "get" || g.verb == "update")
}

func hasLicenseGrant(grants map[grant]bool, installNS string) bool {
	for g := range grants {
		if licenseGrant(g, installNS) {
			return true
		}
	}
	return false
}

// writeAllowed are the only non-read grants: the Lease kwatch holds, the
// license instance Secret and the access reviews the RBAC audit creates.
func writeAllowed(g grant, installNS string) bool {
	if licenseGrant(g, installNS) || keySecretGrant(g, installNS) {
		return true
	}
	if g.group == "authorization.k8s.io" &&
		g.resource == "selfsubjectaccessreviews" && g.verb == "create" {
		return true
	}
	// The single Event write, in kwatch's own namespace only.
	if g.group == "" && g.resource == "events" && g.verb == "create" &&
		g.namespace == installNS {
		return true
	}
	// Update must be limited to kwatch's own Lease by name; create cannot
	// be limited by name in RBAC.
	return g.group == "coordination.k8s.io" && g.resource == "leases" &&
		g.namespace == installNS &&
		(g.verb == "create" || (g.verb == "update" && g.name != ""))
}

func assertFullRBACIsReadOnly(
	t *testing.T, documents []unstructured.Unstructured,
	installNS, lease string,
) {
	t.Helper()
	grants := manifestGrants(t, documents, installNS)
	replica := replicaGrants(t, documents, installNS)
	assertGrantsCoverChecks(t, grants, installNS, lease)
	assertReplicaGrants(t, grants, replica)
	if !grants[grant{"", "*", "*", "", "list", ""}] {
		t.Error("full mode must grant list on every resource")
	}
	for g := range grants {
		if g.verb == "get" && (g.group == "*" || g.resource == "*") {
			// A wildcard get also matches subresources such as
			// pods/exec, pods/attach and nodes/proxy.
			t.Errorf("full mode grants wildcard get on %s/%s",
				g.group, g.resource)
		}
		switch g.verb {
		case "get", "list", "watch":
		default:
			if !writeAllowed(g, installNS) && !replica[g] {
				t.Errorf("full mode grants write %s %s/%s", g.verb,
					g.group, g.resource)
			}
		}
	}
}

// extraLeastPrivilege are grants outside SourceAccess: access reviews,
// KwatchConfig watches, the license instance Secret and custom status
// enrichment.
func extraLeastPrivilege(g grant) bool {
	switch {
	case licenseGrant(g, "kwatch"), keySecretGrant(g, "kwatch"):
		return true
	case g.url != "":
		return true
	case customStatusGroups[g.group]:
		return true
	case g.group == "authorization.k8s.io":
		return g.resource == "selfsubjectaccessreviews" &&
			g.verb == "create"
	case g.group == "" && g.resource == "events" && g.verb == "create":
		return g.namespace == "kwatch"
	case g.group == "kwatch.abahmed.dev":
		return g.resource == "kwatchconfigs"
	}
	return false
}

func assertLeastPrivilegeRBAC(
	t *testing.T, documents []unstructured.Unstructured,
	installNS, lease string,
) {
	t.Helper()
	grants := manifestGrants(t, documents, installNS)
	expected := replicaGrants(t, documents, installNS)
	assertGrantsCoverChecks(t, grants, installNS, lease)
	assertReplicaGrants(t, grants, expected)
	for _, a := range rbac.Checks(installNS, lease, true) {
		if a.NonResourceURL == "" {
			expected[grant{a.Namespace, a.Resource.Group,
				a.Resource.Name, "", a.Verb, a.Name}] = true
		}
	}
	for g := range grants {
		if !expected[g] && !extraLeastPrivilege(g) {
			t.Errorf("manifest grants unused %s %s/%s in %q", g.verb,
				g.group, g.resource, g.namespace)
		}
	}
}

// Leader-election Lease names: the raw manifest's, and the chart's for
// the release renderHelm uses.
const (
	rawLease  = "kwatch-leader"
	helmLease = "architecture-kwatch-leader"
)

// The raw manifests are the least-privilege set, never the wildcard.
func TestRawManifestRBACIsLeastPrivilege(t *testing.T) {
	for _, file := range []string{"deploy.yaml", "deploy-no-secrets.yaml"} {
		documents := readManifestFile(t, "../../deploy/"+file)
		grants := manifestGrants(t, documents, "kwatch")
		for g := range grants {
			if g.group == "*" || g.resource == "*" {
				t.Errorf("%s grants wildcard %+v", file, g)
			}
		}
		// The raw manifests omit the KwatchConfig overlay (see their
		// header), and the variant grants no Secret watch.
		checks := rbac.Checks("kwatch", rawLease, false)
		if file == "deploy-no-secrets.yaml" {
			checks = kube.WithoutResource(checks, kube.SecretsResource)
		}
		expected := replicaGrants(t, documents, "kwatch")
		assertReplicaGrants(t, grants, expected)
		for _, a := range checks {
			if !granted(grants, a) {
				t.Errorf("%s does not grant %+v", file, a)
			}
			if a.NonResourceURL == "" {
				expected[grant{a.Namespace, a.Resource.Group,
					a.Resource.Name, "", a.Verb, a.Name}] = true
			}
		}
		for g := range grants {
			if !expected[g] && !extraLeastPrivilege(g) {
				t.Errorf("%s grants unused %s %s/%s in %q", file, g.verb,
					g.group, g.resource, g.namespace)
			}
		}
	}
}

func TestHelmFullRBACIsReadOnly(t *testing.T) {
	assertFullRBACIsReadOnly(t,
		renderHelm(t, "../../deploy/chart", "--namespace", "kwatch",
			"--set", "rbac.mode=full"),
		"kwatch", helmLease)
}

// The chart's default install is least-privilege, never the wildcard.
func TestHelmDefaultRBACIsLeastPrivilege(t *testing.T) {
	assertLeastPrivilegeRBAC(t,
		renderHelm(t, "../../deploy/chart", "--namespace", "kwatch"),
		"kwatch", helmLease)
}

func TestHelmLeastPrivilegeRBACMatchesSourceAccess(t *testing.T) {
	assertLeastPrivilegeRBAC(t,
		renderHelm(t, "../../deploy/chart", "--namespace", "kwatch",
			"--set", "rbac.mode=least-privilege"),
		"kwatch", helmLease)
}

func TestHelmLeastPrivilegeRBACHasNoWildcards(t *testing.T) {
	grants := manifestGrants(t,
		renderHelm(t, "../../deploy/chart", "--namespace", "kwatch",
			"--set", "rbac.mode=least-privilege"), "kwatch")
	for g := range grants {
		if g.group == "*" || g.resource == "*" {
			t.Errorf("least-privilege grants wildcard %+v", g)
		}
	}
}
