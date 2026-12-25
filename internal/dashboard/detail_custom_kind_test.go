package dashboard

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An operator's own kind may share its name with an object kwatch only
// models, such as an image: it is served by the API, so it has a command.
func TestACustomKindNamedLikeAModelledOneHasACommand(t *testing.T) {
	image := inventory.EntityID{Kind: kube.KindImage,
		Group: "caching.internal.knative.dev", Namespace: "shop",
		Name: "cart"}
	if got := commandsFor(nil, image); len(got) == 0 {
		t.Fatal("no command for a custom object")
	}
	image.Group = ""
	if got := commandsFor(nil, image); len(got) != 0 {
		t.Fatalf("a modelled image has no command: %q", got)
	}
}
