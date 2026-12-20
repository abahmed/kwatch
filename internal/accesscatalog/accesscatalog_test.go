package accesscatalog

import (
	"sort"
	"strings"
	"testing"
)

func TestRenderIsSortedWithoutDuplicates(t *testing.T) {
	lines := strings.Split(strings.TrimSuffix(Render(), "\n"), "\n")
	rows := lines[2:]
	if !strings.HasPrefix(lines[0], "#") || len(rows) == 0 {
		t.Fatalf("unexpected header or empty catalog: %q", lines[:2])
	}
	if !sort.StringsAreSorted(rows) {
		t.Error("rows are not sorted")
	}
	for i := 1; i < len(rows); i++ {
		if rows[i] == rows[i-1] {
			t.Errorf("duplicate row %q", rows[i])
		}
	}
}

func TestRowsHaveSixColumns(t *testing.T) {
	for _, line := range strings.Split(Render(), "\n")[2:] {
		if line != "" && strings.Count(line, "\t") != 5 {
			t.Errorf("row %q does not have six columns", line)
		}
	}
}

func TestToolKindsAreOptional(t *testing.T) {
	for _, row := range Rows() {
		if row.Group == "cert-manager.io" && row.Required {
			t.Errorf("tool kind %+v must not be required", row)
		}
	}
}
