package kube

import (
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"

	"github.com/abahmed/kwatch/internal/inventory"
)

// A Tool is a project installed in the cluster whose objects explain
// kwatch's own incidents: what they say is evidence, never an alert of
// its own. Each tool is data in one tools_*.go file; reading it is
// generic, so adding a tool adds no code.
type Tool struct {
	// Name is the project's name, as users know it.
	Name string
	// Group is the API group whose presence means the tool is installed.
	Group string
	// Products are the kinds of the tool that make another object.
	Products []Product
	// Deploys are the kinds of the tool that record what it deployed.
	Deploys []DeployHistory
	// Uses are the kinds of the tool whose objects depend on another
	// object their spec names.
	Uses []Use
	// Routes are the kinds of the tool that send traffic to Services.
	Routes []Route
	// Repos are the kinds of the tool that tell a repository's address.
	Repos []Repo
	// Refusals are the kinds of the tool whose objects deny creates.
	Refusals []Refusal
	// Health are the kinds of the tool that report health in a status
	// string, not in conditions.
	Health []HealthField
	// Reports are the kinds of the tool read for their conditions alone.
	Reports []inventory.Kind
	// Controllers are the names the tool's controller pods carry in
	// their app.kubernetes.io/part-of, name or instance label (see
	// ControllerOf). Objects of the tool stop being reconciled when
	// they fail.
	Controllers []string
	// Components narrow Controllers for a project that labels all of its
	// workloads alike: the one that reconciles the tool's kinds is a pod
	// whose component, app or name label, or workload name, is one of
	// them or ends in "-" and one (see Controller.IsPart). Unset, every
	// pod Controllers names runs the controller.
	Components []string
	// Controls are the kinds the controllers reconcile, for a tool that
	// shares its API group with another. Unset, they are all of Group's.
	Controls []inventory.Kind
	// Managed are the kinds of the tool whose status lists the objects
	// it applied, and Installs those that install a Helm release.
	Managed  []ResourceList
	Installs []ReleaseSpec
	// Targets are the kinds of the tool whose status names the objects
	// it is acting on.
	Targets []Target
	// Queues are the queues a kind of the tool names in its triggers.
	Queues *QueueSource
	// CSIRefs are the CSI drivers whose pod volumes name an object of
	// the tool.
	CSIRefs []CSIReference
	// Resource, when set, is the resource (plural) whose presence in
	// Group means this tool is installed: for a tool that shares its
	// API group with another (Argo Rollouts and Argo CD).
	Resource string
}

// A Product is a kind of a tool that makes an object of another kind
// from its spec: a Certificate makes the Secret its spec names. The
// made object depends on it, so a pod that fails for want of the
// Secret is explained by the failing object that should make it.
type Product struct {
	// Kind is the kind of the tool's object, lower-cased.
	Kind inventory.Kind
	// Makes is the kind of the object it makes, in its namespace.
	Makes inventory.Kind
	// Name is the spec path of the made object's name. Unset, or empty
	// in the object, the made object takes the tool object's own name.
	Name []string
	// MakesAt is the spec path of the made object's kind, for a tool
	// whose object makes either a Secret or a ConfigMap by its spec
	// ("secret", "configmap"). Set, Makes is unset, and an object that
	// names no such kind makes nothing.
	MakesAt []string
	// NamespaceAt is the spec path of the made object's namespace.
	// Unset, or empty in the object, it is the tool object's own.
	NamespaceAt []string
	// NameRequired marks a tool whose object makes nothing unless its
	// spec names the made object: an empty Name is no product, not the
	// tool object's own name.
	NameRequired bool
	// Anywhere marks a product whose kind and group are not the tool's:
	// any object, of any API group, whose spec has the Name path makes
	// the object. It is for conventions that every provider of a tool
	// follows in its own group (a Crossplane managed resource lives in
	// the group of its provider). Kind is unset.
	Anywhere bool
}

// Tools are the tools kwatch reads, one per tools_*.go file.
var Tools = []Tool{certManager, externalSecrets, vaultSecrets, sealedSecrets,
	argoCD, fluxKustomize, fluxHelm, fluxSources, traefik, traefikLegacy,
	ackExports,
	configConnector, kyverno, gatekeeper, tofuController,
	cloudNativePG, zalandoPostgres, elasticECK, kibanaECK, perconaXtraDB,
	perconaMongo, mongoCommunity, argoRollouts, flagger, contour,
	longhorn, rook, chaosMesh, systemUpgrade, crossplane,
	secretsStore, karpenter, keda}

// productOf is the Product for a kind of an API group: the product the
// kind has by name, else one that fits any kind.
func productOf(group string, kind inventory.Kind) (Product, bool) {
	for _, tool := range Tools {
		if tool.Group != group {
			continue
		}
		for _, p := range tool.Products {
			if p.Kind == kind && !p.Anywhere {
				return p, true
			}
		}
	}
	for _, tool := range Tools {
		for _, p := range tool.Products {
			if p.Anywhere {
				return p, true
			}
		}
	}
	return Product{}, false
}

// namesake reports a type that only shares its name with a kind of the
// Tools: External Secrets has a VaultDynamicSecret generator in a group
// of its own, which is not the Vault operator's.
func namesake(
	gvr schema.GroupVersionResource, kind inventory.Kind,
) bool {
	known := false
	for _, tool := range Tools {
		for _, p := range tool.Products {
			if p.Kind != kind || p.Anywhere {
				continue
			}
			if tool.Group == gvr.Group {
				return false
			}
			known = true
		}
	}
	return known
}

// madeKinds are the kinds a Product may name by its spec (MakesAt).
var madeKinds = map[inventory.Kind]bool{KindSecret: true, KindConfigMap: true}

// MayMake reports whether an object of the product's kind may make an
// object of kind: the kind it makes, or one its spec may name (MakesAt).
func (p Product) MayMake(kind inventory.Kind) bool {
	if len(p.MakesAt) > 0 {
		return madeKinds[kind]
	}
	return p.Makes != "" && p.Makes == kind
}

// producedID is the object a tool's object makes, when its kind makes
// one.
func producedID(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
) (inventory.EntityID, bool) {
	p, ok := productOf(group, kind)
	if !ok {
		return inventory.EntityID{}, false
	}
	makes := p.Makes
	if len(p.MakesAt) > 0 {
		makes = KindFor(specString(u, p.MakesAt, ""))
		if !madeKinds[makes] {
			return inventory.EntityID{}, false
		}
	}
	name := specString(u, p.Name, u.GetName())
	if p.NameRequired && specString(u, p.Name, "") == "" {
		return inventory.EntityID{}, false
	}
	namespace := specString(u, p.NamespaceAt, u.GetNamespace())
	if namespace == "" {
		return inventory.EntityID{}, false
	}
	return inventory.CoreID(makes, namespace, name), true
}

// specString is the string at a spec path of u, or fallback when the
// path is unset or the string empty.
func specString(
	u *unstructured.Unstructured, path []string, fallback string,
) string {
	if len(path) == 0 {
		return fallback
	}
	value, _, _ := unstructured.NestedString(
		u.Object, append([]string{"spec"}, path...)...)
	if value == "" {
		return fallback
	}
	return value
}

// keepProductName copies the spec fields that name the made object
// (its name, kind and namespace) into a status-only copy of u, which
// keeps only a subset of the spec: the relation needs them.
func keepProductName(u, out *unstructured.Unstructured) {
	gvk := u.GroupVersionKind()
	p, ok := productOf(gvk.Group, KindFor(gvk.Kind))
	if !ok {
		return
	}
	for _, path := range [][]string{p.Name, p.MakesAt, p.NamespaceAt} {
		if len(path) > 0 {
			keepScalar(u, out, append([]string{"spec"}, path...))
		}
	}
}
