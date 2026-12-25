package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A release goes out while the Service its pods call loses its backend:
// the call fails with or without the release. A release that set the
// call, or one beside a Service that was down long before, stays blamed.
func TestReleaseIsNotBlamedForACalleeThatIsDown(t *testing.T) {
	api := inventory.CoreID(kube.KindDeployment, "shop", "api")
	redis := inventory.CoreID(kube.KindDeployment, "shop", "redis")
	for _, tc := range []struct {
		name  string
		field inventory.FieldChange
		scale time.Duration // of redis, before the release
		want  inventory.EntityID
	}{
		{"harmless edit", inventory.FieldChange{
			Path: "spec.template.annotations", After: "dark"}, 0, redis},
		{"the release set the call", inventory.FieldChange{
			Path:  "spec.template.spec.containers.app.env.CACHE",
			After: "redis:6379"}, 0, api},
		{"down long before the release", inventory.FieldChange{
			Path: "spec.template.annotations", After: "dark"}, 20 * time.Minute, api},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			_, pods, _ := redisFixture(f, 1, 0)
			release := t0.Add(time.Minute)
			f.changes[redis] = []inventory.Change{{Entity: redis,
				At: release.Add(-tc.scale),
				Fields: []inventory.FieldChange{{
					Path: replicasField, Before: "1", After: "0"}}}}
			f.changes[api] = []inventory.Change{{Entity: api,
				At: release, Fields: []inventory.FieldChange{tc.field}}}
			failAPI(f, pods, refusedRedis)
			c, ok := f.explain().CauseOf(containerOf(pods[0]))
			if !ok || c.Root != tc.want {
				t.Fatalf("cause %s, want %s", c.Root, tc.want)
			}
		})
	}
}
