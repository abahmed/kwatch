package question

import "testing"

func TestPatternCompilesOnFirstUse(t *testing.T) {
	p := Words(`\b(\d+) pods?\b`)
	if p.re != nil {
		t.Fatal("compiled before it was used")
	}
	if got := p.FindStringSubmatch("it has 3 pods"); len(got) != 2 ||
		got[1] != "3" {
		t.Fatalf("groups = %q", got)
	}
	if p.re == nil || p.MatchString("no number of pods") {
		t.Fatal("the compiled pattern is not kept or matches too much")
	}
}
