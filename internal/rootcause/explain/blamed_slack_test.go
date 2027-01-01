package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// The solver blames a change made up to TemporalSlack after the failures
// began (clock skew, a detector's delay), so the record of such a cause
// names the change it blames: its time, image and rollback.
func TestAChangeBlamedInsideTheSlackStaysOnTheRecord(t *testing.T) {
	for _, edit := range []string{"secret", "rollout"} {
		for _, after := range []time.Duration{-30 * time.Second,
			30 * time.Second} {
			f := newFixture(t)
			pods := f.workload("shop", "api", 2)
			changed := inventory.CoreID(kube.KindDeployment, "shop", "api")
			path, text := "spec.template.spec.containers[app].image",
				"panic: nil pointer dereference"
			if edit == "secret" {
				changed = usesSecret(f, "db-creds", pods...)
				path, text = "data.password", "parsing config: invalid syntax"
			}
			for _, pod := range pods {
				f.fail(containerOf(pod), "CrashLoop", failingH, 4, text)
			}
			f.changes[changed] = append(f.changes[changed], inventory.Change{
				Entity: changed, At: t0.Add(4*time.Minute + after),
				Fields: []inventory.FieldChange{{Path: path, After: "x"}}})
			s := f.snapshot()
			c, ok := Explain(s).CauseOf(containerOf(pods[0]))
			if !ok || c.Root != changed {
				t.Fatalf("%s %v after: cause %v, want %v", edit, after,
					c.Root, changed)
			}
			if s.Record(c).Change == nil {
				t.Errorf("%s %v after: the record names no change", edit,
					after)
			}
		}
	}
}
