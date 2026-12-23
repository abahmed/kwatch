package kube

import (
	"slices"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/abahmed/kwatch/internal/format"
	"github.com/abahmed/kwatch/internal/inventory"
)

// AttrDeploys lists what a GitOps application deployed, newest first:
// one "<started>|<finished>|<revision>|<repository>" line per deploy,
// times in RFC 3339, the start empty when the tool does not record it.
// A workload change made during a deploy came from that revision.
const AttrDeploys = "gitops.deploys"

// maxDeploys bounds AttrDeploys.
const maxDeploys = 10

// deployFields is the number of fields of an AttrDeploys line.
const deployFields = 4

// deploySlack is how far outside a deploy's recorded times a change may
// fall and still be part of it: the tool stamps its times around the
// writes, and clocks differ by a little.
const deploySlack = time.Minute

// A DeployHistory says where a GitOps tool's object lists the revisions
// it deployed. Paths inside an entry are relative to the entry.
type DeployHistory struct {
	// Kind is the kind of the application object, lower-cased.
	Kind inventory.Kind
	// App is the tool's name in a change's application ("argocd" in
	// "argocd/shop"), as GitOpsApp writes it.
	App string
	// List is the path of the history list, oldest entry first.
	List []string
	// Started, Finished, Revision and Repo are paths in an entry. A
	// tool that records no start leaves Started unset (see Lead), and
	// one that names no repository in an entry leaves Repo unset (see
	// SourceRef).
	Started, Finished, Revision, Repo []string
	// Revisions and Sources are the lists an entry of an application
	// with several sources has instead: one revision per source.
	Revisions, Sources []string
	// NewestFirst marks a list that starts with its newest entry.
	NewestFirst bool
	// Lead is how long before Finished a deploy may have begun, for a
	// tool that records only when it finished.
	Lead time.Duration
	// After, when set, is the marker the commit follows in a revision
	// ("sha1:" in "main@sha1:<commit>"). A revision without the marker
	// is no commit and its entry is skipped.
	After string
	// SourceRef is the spec path of the reference ({kind, name,
	// namespace}) to the object that tells the repository (Repo).
	SourceRef []string
	// Managers are the field managers the tool writes objects as. Only
	// a change one of them made is traced to a deploy: an edit or a
	// restart by anyone else during a deploy is not part of it.
	Managers []string
}

// setDeploys records AttrDeploys for an application object.
func setDeploys(
	group string, kind inventory.Kind, u *unstructured.Unstructured,
	attrs map[string]inventory.Value,
) {
	h, ok := deployHistoryOf(group, kind)
	if !ok {
		return
	}
	entries, _, _ := unstructured.NestedSlice(u.Object, h.List...)
	if !h.NewestFirst {
		slices.Reverse(entries)
	}
	var lines []string
	for i, entry := range entries {
		var older any
		if i+1 < len(entries) {
			older = entries[i+1]
		}
		if line, ok := deployLine(h, oneSource(h, entry, older)); ok {
			if lines = append(lines, line); len(lines) == maxDeploys {
				break
			}
		}
	}
	if len(lines) > 0 {
		attrs[AttrDeploys] = inventory.Text(strings.Join(lines, "\n"))
	}
	setSourceRef(h, u, attrs)
}

// deployLine is the AttrDeploys line of one history entry. An entry
// without a finish time or a commit or tag is skipped.
func deployLine(h DeployHistory, entry any) (string, bool) {
	m, ok := entry.(map[string]any)
	if !ok {
		return "", false
	}
	read := func(path []string) string {
		value, _, _ := unstructured.NestedString(m, path...)
		return strings.TrimSpace(value)
	}
	finished, revision := read(h.Finished), commitOf(h, read(h.Revision))
	end, err := time.Parse(time.RFC3339, finished)
	if err != nil || !format.ValidRevision(revision) {
		return "", false
	}
	started := read(h.Started)
	if started == "" && h.Lead > 0 {
		started = end.Add(-h.Lead).UTC().Format(time.RFC3339)
	}
	repo, _ := format.RepoURL(read(h.Repo))
	return strings.Join([]string{started, finished, revision,
		repo}, "|"), true
}

// commitOf is the commit or tag of a recorded revision: the revision
// itself, or the text after the tool's marker ("" when it has none).
func commitOf(h DeployHistory, revision string) string {
	if h.After == "" {
		return revision
	}
	i := strings.LastIndex(revision, h.After)
	if i < 0 || (i > 0 && revision[i-1] != '@') {
		return ""
	}
	commit := revision[i+len(h.After):]
	if strings.Trim(commit, "0123456789abcdef") != "" {
		return ""
	}
	return commit
}

func deployHistoryOf(
	group string, kind inventory.Kind,
) (DeployHistory, bool) {
	for _, tool := range Tools {
		for _, h := range tool.Deploys {
			if tool.Group == group && h.Kind == kind {
				return h, true
			}
		}
	}
	return DeployHistory{}, false
}
