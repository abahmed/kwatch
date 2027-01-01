package question

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

// TestReaderMatchesReference compares with the numbers of the reference
// program. It needs the model file, which is not in the repository.
func TestReaderMatchesReference(t *testing.T) {
	path := os.Getenv("KWATCH_QUESTION_MODEL")
	if path == "" {
		t.Skip("KWATCH_QUESTION_MODEL is not set")
	}
	r, err := Open(path, 4)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path + ".ref.json")
	if err != nil {
		t.Fatal(err)
	}
	var refs []struct {
		Q, Clean string
		IDs      []int
		Vec      []float32
		P        []float64
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		t.Fatal(err)
	}
	if n := os.Getenv("KWATCH_QUESTION_ALL"); n == "" {
		refs = refs[:60]
	}
	same, worst, off := 0, 1.0, 0.0
	start := time.Now()
	for _, ref := range refs {
		ids := r.tokens.encode(ref.Clean)
		if !slices.Equal(ids, ref.IDs) {
			t.Errorf("%q: tokens %v, want %v", ref.Clean, ids, ref.IDs)
			continue
		}
		if ref.Vec != nil {
			got := unit(r.w.encode(ids, r.threads))
			worst = min(worst, float64(product(got, unit(ref.Vec))))
		}
		p := r.kinds(r.classes(r.w.encode(ids, r.threads)))
		for k := range p {
			off = max(off, math.Abs(p[k]-ref.P[k]))
		}
		if at(p) == at(ref.P) {
			same++
		}
	}
	t.Logf("same kind %d of %d, least alike vector %.5f, "+
		"largest difference %.3f, %v a question", same, len(refs), worst,
		off, time.Since(start)/time.Duration(len(refs)))
	if same*100 < len(refs)*98 || worst < .99 {
		t.Error("the Go model does not match the reference")
	}
}

func at(p []float64) int {
	return slices.Index(p, slices.Max(p))
}

// The fact chosen here must be the one chosen in the experiment.
func TestReaderMatchesFacts(t *testing.T) {
	path := os.Getenv("KWATCH_QUESTION_MODEL")
	raw, err := os.ReadFile(path + ".facts.json")
	if path == "" || err != nil {
		t.Skip("no reference for the facts")
	}
	r, err := Open(path, 4)
	if err != nil {
		t.Fatal(err)
	}
	var refs []struct {
		Clean, Topic, Fact string
		Near               float64
	}
	if err := json.Unmarshal(raw, &refs); err != nil {
		t.Fatal(err)
	}
	same, off := 0, 0.0
	for _, ref := range refs[:40] {
		kind := Kind{Topic: ref.Topic}
		r.fact(r.w.encode(r.tokens.encode(ref.Clean), r.threads), &kind)
		off = max(off, math.Abs(kind.FactNear-ref.Near))
		if kind.Fact == ref.Fact {
			same++
		}
	}
	t.Logf("same fact %d of 40, largest difference %.3f", same, off)
	if same < 38 {
		t.Errorf("only %d facts of 40 are the same", same)
	}
}
