package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	deployCommit   = "952c55bb1b7db977d6de38b08974e83d07b27174"
	previousCommit = "1111111111111111111111111111111111111111"
)

// A rollout made by a GitOps tool names the revision the tool was
// deploying; a revision the object records itself is kept.
func TestBlamedChangeNamesTheDeployedRevision(t *testing.T) {
	f := newFixture(t)
	f.observe(inventory.NewEntityID("argoproj.io", "application", "argocd",
		"shop"), map[string]inventory.Value{
		kube.AttrDeploys: inventory.Text("2026-12-14T12:23:25Z|" +
			"2026-12-14T12:23:27Z|" + deployCommit +
			"|https://github.com/example/deploy\n" +
			"2026-12-14T09:00:00Z|2026-12-14T09:00:02Z|" + previousCommit +
			"|https://github.com/example/deploy")})
	at := time.Date(2026, 12, 14, 12, 23, 26, 0, time.UTC)

	change := inventory.Change{App: "argocd/shop", At: at,
		Actor: "argocd-controller"}
	WithDeploySource(f.model, &change)
	if change.Commit != deployCommit || change.Previous != previousCommit ||
		change.Repo != "https://github.com/example/deploy" {
		t.Fatalf("change = %+v, want the deployed revision", change)
	}

	own := inventory.Change{App: "argocd/shop", At: at,
		Actor: "argocd-controller", Commit: "v1.2.0"}
	WithDeploySource(f.model, &own)
	if own.Commit != "v1.2.0" || own.Repo != "" || own.Previous != "" {
		t.Fatalf("change = %+v, want its own revision kept", own)
	}
}
