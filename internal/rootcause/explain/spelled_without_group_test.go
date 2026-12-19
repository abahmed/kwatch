package explain

import (
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
)

// countingReader counts the namespace listings a view asks for.
type countingReader struct {
	inventory.Reader
	listings int
}

func (r *countingReader) EntitiesIn(
	kind inventory.Kind, namespace string,
) []inventory.EntityID {
	r.listings++
	return r.Reader.EntitiesIn(kind, namespace)
}

// spelledByScan is spelledWithoutGroup without the memo: the answer the
// memo must keep.
func spelledByScan(model inventory.Reader, id inventory.EntityID) bool {
	if id.Group != "" {
		return false
	}
	for _, other := range model.EntitiesIn(id.Kind, id.Namespace) {
		if other.Group != "" && other.Name == id.Name {
			return true
		}
	}
	return false
}

// A reference without a group answers as a scan of its namespace does,
// and the namespace is listed once per kind however many references
// are asked about.
func TestSpelledWithoutGroupListsANamespaceOnce(t *testing.T) {
	f := newFixture(t)
	f.add(inventory.EntityID{Group: "cert-manager.io", Kind: "issuer",
		Namespace: "shop", Name: "letsencrypt"},
		inventory.EntityID{Kind: "issuer", Namespace: "shop",
			Name: "core"})
	refs := []inventory.EntityID{
		{Kind: "issuer", Namespace: "shop", Name: "letsencrypt"},
		{Kind: "issuer", Namespace: "shop", Name: "core"},
		{Kind: "issuer", Namespace: "shop", Name: "gone"},
		{Kind: "issuer", Namespace: "other", Name: "letsencrypt"},
		{Group: "cert-manager.io", Kind: "issuer", Namespace: "shop",
			Name: "letsencrypt"},
	}
	reader := &countingReader{Reader: f.model}
	snapshot := f.snapshot()
	snapshot.Model = reader
	v := newView(snapshot)
	for round := 0; round < 3; round++ {
		for _, id := range refs {
			if got, want := v.spelledWithoutGroup(id),
				spelledByScan(f.model, id); got != want {
				t.Fatalf("%s: got %v, want %v", id, got, want)
			}
		}
	}
	if reader.listings != 2 {
		t.Fatalf("listed %d namespaces, want 2", reader.listings)
	}
}

func BenchmarkSpelledWithoutGroup(b *testing.B) {
	f := newFixture(&testing.T{})
	for i := 0; i < 500; i++ {
		f.add(inventory.EntityID{Group: "example.com", Kind: "store",
			Namespace: "shop", Name: "store-" + string(rune('a'+i%26)) +
				string(rune('a'+i/26))})
	}
	id := inventory.EntityID{Kind: "store", Namespace: "shop",
		Name: "missing"}
	v := newView(f.snapshot())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v.spelledWithoutGroup(id)
	}
}
