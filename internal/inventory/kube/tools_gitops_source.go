package kube

import (
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrDeploySource names the object an application deploys from, as
// "<kind>/<namespace>/<name>", when the application's own history does
// not say where its repository is.
const AttrDeploySource = "gitops.source"

// AttrRepoURL is the web address of the repository a source object
// reads, as format.RepoURL accepts it.
const AttrRepoURL = "gitops.repo"

// A Repo is a kind of a tool that tells the address of a repository in
// its spec: the source object of a GitOps application.
type Repo struct {
	// Kind is the kind of the source object, lower-cased.
	Kind inventory.Kind
	// URL is the spec path of the repository address.
	URL []string
}

// setSourceRef records AttrDeploySource for an application whose
// history names no repository.
func setSourceRef(
	h DeployHistory, u *unstructured.Unstructured,
	attrs map[string]inventory.Value,
) {
	if len(h.SourceRef) == 0 {
		return
	}
	spec := append([]string{"spec"}, h.SourceRef...)
	kind, _, _ := unstructured.NestedString(u.Object, append(spec, "kind")...)
	name, _, _ := unstructured.NestedString(u.Object, append(spec, "name")...)
	ns, _, _ := unstructured.NestedString(
		u.Object, append(spec, "namespace")...)
	if ns == "" {
		ns = u.GetNamespace()
	}
	if kind != "" && name != "" {
		attrs[AttrDeploySource] = inventory.Text(
			strings.ToLower(kind) + "/" + ns + "/" + name)
	}
}

// setRepoURL records AttrRepoURL for a source object.
func setRepoURL(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	attrs map[string]inventory.Value,
) {
	for _, tool := range Tools {
		for _, r := range tool.Repos {
			if tool.Group != group || r.Kind != kind {
				continue
			}
			raw, _, _ := unstructured.NestedString(
				u.Object, append([]string{"spec"}, r.URL...)...)
			if repo, ok := format.RepoURL(raw); ok {
				attrs[AttrRepoURL] = inventory.Text(repo)
			}
		}
	}
}

// sourceRepo is the repository of the source object an application
// names (AttrDeploySource), or "" when it names none or none is known.
func sourceRepo(model inventory.Reader, app inventory.Entity) string {
	parts := strings.Split(textOf(app, AttrDeploySource), "/")
	if len(parts) != 3 {
		return ""
	}
	for _, tool := range Tools {
		for _, r := range tool.Repos {
			if string(r.Kind) != parts[0] {
				continue
			}
			id := inventory.NewEntityID(
				GroupFor(tool.Group), r.Kind, parts[1], parts[2])
			if source, ok := model.Entity(id); ok {
				return textOf(source, AttrRepoURL)
			}
		}
	}
	return ""
}
