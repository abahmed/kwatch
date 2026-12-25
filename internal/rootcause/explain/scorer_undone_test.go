package explain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

func edit(at time.Time, path, before, after string) inventory.Change {
	return inventory.Change{At: at, Fields: []inventory.FieldChange{
		{Path: path, Before: before, After: after}}}
}

func TestUndoneAtNeedsEveryFieldBack(t *testing.T) {
	t0 := time.Date(2026, 9, 29, 10, 0, 0, 0, time.UTC)
	t1, t2 := t0.Add(time.Minute), t0.Add(2*time.Minute)
	bad := edit(t0, "data.PORT", "80", "81")
	assert.Equal(t, t1, undoneAt([]inventory.Change{bad,
		edit(t1, "data.PORT", "81", "80")}))
	assert.Zero(t, undoneAt([]inventory.Change{bad}), "still edited")
	assert.Zero(t, undoneAt([]inventory.Change{bad,
		edit(t1, "data.PORT", "81", "82")}), "edited to another value")
	assert.Zero(t, undoneAt([]inventory.Change{bad,
		edit(t1, "data.HOST", "a", "b"),
		edit(t2, "data.PORT", "81", "80")}), "another field still differs")
	assert.Zero(t, undoneAt([]inventory.Change{{At: t0, Created: true},
		bad, edit(t1, "data.PORT", "81", "80")}), "created in between")
}

func TestImageNameDropsRegistryTagAndDigest(t *testing.T) {
	for image, want := range map[string]string{
		"ingest": "ingest", "ingest:9": "ingest",
		"registry.example.com:5000/team/ingest":           "ingest",
		"registry.example.com/ingest:9@sha256:0123456789": "ingest",
	} {
		assert.Equal(t, want, imageName(image), image)
	}
}
