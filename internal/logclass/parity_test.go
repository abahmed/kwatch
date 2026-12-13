package logclass

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"testing"
)

type parityRow struct {
	Line string             `json:"line"`
	P    map[string]float64 `json:"p"`
}

// TestModelMatchesTrainer holds the Go classifier to the trainer: for
// 2000 lines the probabilities differ by less than 1e-3 and the class
// is the same.
func TestModelMatchesTrainer(t *testing.T) {
	m, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/parity.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	rows, worst, wrongClass := 0, 0.0, 0
	for sc.Scan() {
		var row parityRow
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		rows++
		got := m.Scores(row.Line)
		want, top := "", -1.0
		for c, p := range row.P {
			worst = math.Max(worst,
				math.Abs(float64(got[Class(c)])-p))
			if p > top {
				want, top = c, p
			}
		}
		if best := argmax(got); string(best) != want {
			wrongClass++
			t.Errorf("class %s, trainer %s for %q", best, want,
				short(row.Line))
		}
	}
	if rows != 2000 {
		t.Fatalf("parity rows = %d, want 2000", rows)
	}
	t.Logf("parity: %d lines, max probability gap %.2e", rows, worst)
	if worst >= 1e-3 {
		t.Errorf("probability gap %.2e, want < 1e-3", worst)
	}
}

func argmax(s map[Class]float32) Class {
	best, top := Unknown, float32(-1)
	for c, p := range s {
		if p > top || (p == top && c < best) {
			best, top = c, p
		}
	}
	return best
}

func short(s string) string {
	if r := []rune(s); len(r) > 80 {
		return string(r[:80])
	}
	return s
}
