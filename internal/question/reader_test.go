package question

import "testing"

func TestAlsoOnlyForCloseKinds(t *testing.T) {
	for _, c := range []struct {
		first, second string
		lead          float64
		want          string
	}{
		{"state", "changes", .3, "changes"},
		{"changes", "state", .3, "state"},
		{"problems", "logs", .7, "logs"},
		{"metrics", "problems", .71, ""},
		{"problems", "fix", .1, ""},
		{"other", "state", .1, ""},
	} {
		if got := also(c.first, c.second, c.lead); got != c.want {
			t.Errorf("%s, %s at %v: %q, want %q", c.first, c.second,
				c.lead, got, c.want)
		}
	}
}
