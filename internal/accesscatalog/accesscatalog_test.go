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

// The replicas touch only kwatch's own StatefulSet, its ordinals and their
// claims, by name, and none of it is required: without it kwatch runs
// with one pod.
func TestReplicaRowsNameOwnObjectsOnly(t *testing.T) {
	want := map[string]bool{"apps/statefulsets get": false,
		"/pods patch": false, "/pods delete": false,
		"/persistentvolumeclaims delete":    false,
		"/secrets update kwatch-replica-ca": false}
	for _, row := range Rows() {
		key := row.Group + "/" + row.Resource + " " + row.Verb
		if row.Resource == "secrets" {
			key += " " + row.Name
		}
		if _, ok := want[key]; !ok || row.Namespace != Namespace {
			continue
		}
		want[key] = true
		if row.Name == "" || row.Required {
			t.Errorf("row %+v must be optional and by name", row)
		}
		if row.Resource == "pods" &&
			!strings.HasPrefix(row.Name, StatefulSet+"-") {
			t.Errorf("row %+v names a pod that is not kwatch's", row)
		}
	}
	for key, seen := range want {
		if !seen {
			t.Errorf("no row for %s", key)
		}
	}
}
