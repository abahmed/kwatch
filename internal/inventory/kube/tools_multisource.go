package kube

import "k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

// oneSource reads an entry of several sources as an entry of the one
// that changed since older. With one source that is it; else exactly
// one revision must differ, over the same repositories. When none or
// several differ, no source is named and the entry records nothing.
func oneSource(h DeployHistory, entry, older any) any {
	m, ok := entry.(map[string]any)
	if !ok || len(h.Revisions) == 0 {
		return entry
	}
	revisions, _, _ := unstructured.NestedStringSlice(m, h.Revisions...)
	if len(revisions) == 0 {
		return entry
	}
	repos := sourceRepos(h, m)
	at := 0
	if len(revisions) > 1 {
		if at = changedSource(h, older, revisions, repos); at < 0 {
			return nil
		}
	}
	repo := ""
	if at < len(repos) {
		repo = repos[at]
	}
	out := map[string]any{}
	for key, value := range m {
		out[key] = value
	}
	_ = unstructured.SetNestedField(out, revisions[at], h.Revision...)
	_ = unstructured.SetNestedField(out, repo, h.Repo...)
	return out
}

// changedSource is the index of the one revision that differs from
// older's, or -1.
func changedSource(
	h DeployHistory, older any, revisions, repos []string,
) int {
	m, ok := older.(map[string]any)
	if !ok {
		return -1
	}
	before, _, _ := unstructured.NestedStringSlice(m, h.Revisions...)
	was := sourceRepos(h, m)
	if len(before) != len(revisions) || len(was) != len(repos) {
		return -1
	}
	at := -1
	for i := range revisions {
		if i < len(repos) && was[i] != repos[i] {
			return -1
		}
		if before[i] != revisions[i] {
			if at >= 0 {
				return -1
			}
			at = i
		}
	}
	return at
}

// sourceRepos are the repository addresses of an entry's sources.
func sourceRepos(h DeployHistory, m map[string]any) []string {
	list, _, _ := unstructured.NestedSlice(m, h.Sources...)
	out := make([]string, len(list))
	for i, item := range list {
		source, _ := item.(map[string]any)
		out[i] = str(source, "repoURL")
	}
	return out
}
