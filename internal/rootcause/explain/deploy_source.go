package explain

import (
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// WithDeploySource fills in the repository, revision and previous
// revision of a change a GitOps tool made, from the tool's own record of
// what it deployed at that moment (kube.DeployedRevision,
// kube.PreviousRevision), when the object records no revision. The tool
// writes its record as the deploy ends, after the change, so this is
// read when the cause is recorded, not when the change is.
func WithDeploySource(model inventory.Reader, change *inventory.Change) {
	if change.Commit != "" || change.App == "" {
		return
	}
	repo, revision, ok := kube.DeployedRevision(model, change.App,
		change.Actor, change.At)
	if !ok {
		return
	}
	change.Commit = revision
	if change.Repo == "" {
		change.Repo = repo
	}
	change.Previous, _ = kube.PreviousRevision(model, change.App,
		change.Actor, change.At)
}
