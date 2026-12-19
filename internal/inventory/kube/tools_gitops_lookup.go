package kube

import (
	"slices"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
)

// DeployedRevision is the repository and revision a GitOps application
// (a change's App, "argocd/shop") was deploying when its tool, writing
// as actor, made a change at at: the deploy whose recorded times hold
// it, give or take deploySlack. ok is false when no application or
// deploy matches, or another writer made the change.
func DeployedRevision(
	model inventory.Reader, app, actor string, at time.Time,
) (repo, revision string, ok bool) {
	tool, name, found := strings.Cut(app, "/")
	if !found || name == "" || at.IsZero() {
		return "", "", false
	}
	for _, id := range applications(model, tool, name, actor) {
		e, exists := model.Entity(id)
		if !exists {
			continue
		}
		if repo, revision, ok = deployAt(textOf(e, AttrDeploys), at); ok {
			if repo == "" {
				repo = sourceRepo(model, e)
			}
			return repo, revision, true
		}
	}
	return "", "", false
}

// applications are the application objects of a tool with a name, when
// actor is one of the tool's writers: the object's own name, or
// "<namespace>_<name>" when the tool runs applications outside its own
// namespace.
func applications(
	model inventory.Reader, tool, name, actor string,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, t := range Tools {
		for _, h := range t.Deploys {
			if h.App != tool || !slices.Contains(h.Managers, actor) {
				continue
			}
			out = append(out, namedApps(model, t.Group, h.Kind, name)...)
		}
	}
	return out
}

// namedApps are the objects of a kind of group called name, or
// "<namespace>_<name>".
func namedApps(
	model inventory.Reader, group string, kind inventory.Kind, name string,
) []inventory.EntityID {
	var out []inventory.EntityID
	for _, id := range model.Entities(kind) {
		if id.Group == group && (id.Name == name ||
			id.Namespace+"_"+id.Name == name) {
			out = append(out, id)
		}
	}
	return out
}

// PreviousRevision is the revision the application deployed before the
// deploy DeployedRevision finds for the same arguments: the next older
// recorded deploy of another revision, from the same repository when
// both name one. ok is false when there is none.
func PreviousRevision(
	model inventory.Reader, app, actor string, at time.Time,
) (revision string, ok bool) {
	tool, name, found := strings.Cut(app, "/")
	if !found || name == "" || at.IsZero() {
		return "", false
	}
	for _, id := range applications(model, tool, name, actor) {
		e, exists := model.Entity(id)
		if !exists {
			continue
		}
		lines := strings.Split(textOf(e, AttrDeploys), "\n")
		if i, hit := deployIndex(lines, at); hit {
			return olderRevision(lines, i)
		}
	}
	return "", false
}

// olderRevision is the revision of the first deploy after lines[i]
// (older: AttrDeploys is newest first) that is not lines[i]'s own and
// is from its repository.
func olderRevision(lines []string, i int) (string, bool) {
	now := strings.Split(lines[i], "|")
	for _, line := range lines[i+1:] {
		fields := strings.Split(line, "|")
		if len(fields) != deployFields || fields[2] == now[2] {
			continue
		}
		if now[3] != "" && fields[3] != "" && now[3] != fields[3] {
			continue
		}
		return fields[2], true
	}
	return "", false
}

// deployAt finds the deploy in AttrDeploys lines whose times hold at.
func deployAt(lines string, at time.Time) (repo, revision string, ok bool) {
	split := strings.Split(lines, "\n")
	i, ok := deployIndex(split, at)
	if !ok {
		return "", "", false
	}
	fields := strings.Split(split[i], "|")
	return fields[3], fields[2], true
}

// deployIndex is the index of the line of the deploy whose times hold
// at.
func deployIndex(lines []string, at time.Time) (int, bool) {
	for i, line := range lines {
		fields := strings.Split(line, "|")
		if len(fields) != deployFields {
			continue
		}
		finished, err := time.Parse(time.RFC3339, fields[1])
		if err != nil {
			continue
		}
		started, err := time.Parse(time.RFC3339, fields[0])
		if err != nil {
			started = finished
		}
		if !at.Before(started.Add(-deploySlack)) &&
			!at.After(finished.Add(deploySlack)) {
			return i, true
		}
	}
	return 0, false
}
