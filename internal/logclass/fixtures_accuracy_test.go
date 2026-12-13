package logclass

import (
	"bufio"
	"encoding/json"
	"os"
	"testing"
)

type labelled struct {
	Line  string `json:"line"`
	Class string `json:"class"`
}

func readLabelled(t *testing.T, name string) []labelled {
	t.Helper()
	f, err := os.Open("../../tools/logmodel/data/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []labelled
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var r labelled
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// wrongCauses counts lines that get a cause other than their label. A
// line the model leaves unclassified is never wrong.
func wrongCauses(t *testing.T, name string) (wrong, total int) {
	t.Helper()
	for _, r := range readLabelled(t, name) {
		total++
		if c, _, ok := Classify(r.Line); ok && string(c) != r.Class {
			wrong++
			t.Logf("%s: %s, labelled %s: %q", name, c, r.Class,
				short(r.Line))
		}
	}
	return wrong, total
}

// TestClassifyFixtureLinesNameNoWrongCause is the CI bar: not one
// wrong cause on the lines of the kwatch fixtures and the fresh set.
func TestClassifyFixtureLinesNameNoWrongCause(t *testing.T) {
	for _, name := range []string{"test-fixtures.jsonl",
		"test-fresh.jsonl"} {
		wrong, total := wrongCauses(t, name)
		t.Logf("%s: %d wrong of %d", name, wrong, total)
		if wrong != 0 {
			t.Errorf("%s: %d wrong causes, want 0", name, wrong)
		}
	}
}

// TestClassifyBigSetKeepsWrongCausesLow holds the independent set to
// the measured 2.1%, with room up to 2.5%.
func TestClassifyBigSetKeepsWrongCausesLow(t *testing.T) {
	wrong, total := wrongCauses(t, "bigtest.jsonl")
	t.Logf("bigtest: %d wrong of %d", wrong, total)
	if float64(wrong) > 0.025*float64(total) {
		t.Errorf("%d wrong of %d, want at most 2.5%%", wrong, total)
	}
}
