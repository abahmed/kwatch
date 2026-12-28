package incident

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// imageAt is an edit of the image of api, minute minutes in.
func imageAt(minute int, before, after string) inventory.Change {
	change := image(before, after)
	change.Entity = entity(kube.KindDeployment, "api")
	change.At = at(time.Duration(minute) * time.Minute)
	return change
}

func TestRolledBackNeedsTheOldValuesBack(t *testing.T) {
	other := imageAt(1, "v1", "v2")
	other.Entity = entity(kube.KindDeployment, "db")
	twoFields := imageAt(1, "v1", "v2")
	twoFields.Fields = append(twoFields.Fields, inventory.FieldChange{
		Path: "spec.template.env.MODE", Before: "a", After: "b"})
	created := imageAt(1, "v1", "v2")
	created.Created = true
	for _, c := range []struct {
		name   string
		known  []inventory.Change
		change inventory.Change
		want   bool
	}{
		{"back", []inventory.Change{imageAt(1, "v1", "v2")},
			imageAt(5, "v2", "v1"), true},
		{"back over two", []inventory.Change{imageAt(3, "v2", "v3"),
			imageAt(1, "v1", "v2")}, imageAt(5, "v3", "v1"), true},
		{"forward", []inventory.Change{imageAt(1, "v1", "v2")},
			imageAt(5, "v2", "v3"), false},
		{"nothing known", nil, imageAt(5, "v2", "v1"), false},
		{"another workload", []inventory.Change{other},
			imageAt(5, "v2", "v1"), false},
		{"half of it", []inventory.Change{twoFields},
			imageAt(5, "v2", "v1"), false},
		{"a creation", []inventory.Change{created},
			imageAt(5, "v2", "v1"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			var p Incident
			p.Journal.Changes = c.known
			assert.Equal(t, c.want, p.RolledBack(c.change))
		})
	}
}
