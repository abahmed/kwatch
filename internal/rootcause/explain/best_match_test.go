package explain

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
)

// bestMatchOf is the row a candidate names its cause by when it covers
// each effect by the row listed for it.
func bestMatchOf(rows map[string]string, priors map[string]float64) string {
	c := &candidate{covers: map[inventory.EntityID]coverage{}}
	for effect, name := range rows {
		id := inventory.CoreID("container", "ns", effect)
		c.setCover(id, coverage{
			match: rowMatch{row: Row{Name: name, Prior: priors[name]}},
			link:  linkOf(name),
			chain: hops(id, name),
		})
	}
	return c.bestMatch().match.row.Name
}

// linkOf is the link of a row: its own part for "near", else a call.
func linkOf(name string) LinkType {
	if name == "near" {
		return LinkSelf
	}
	return LinkResolvesVia
}

// hops is a chain of two for rows named "near", three otherwise.
func hops(id inventory.EntityID, name string) []inventory.EntityID {
	if name == "near" {
		return []inventory.EntityID{id, id}
	}
	return []inventory.EntityID{id, id, id}
}

// Rows of the same prior: the candidate's own part wins even when a farther row
// explains more failures.
func TestBestMatchTieGoesToTheOwnPart(t *testing.T) {
	priors := map[string]float64{"near": 0.7, "far": 0.7}
	rows := map[string]string{
		"a1": "far", "a2": "far", "a3": "far", "z1": "near",
	}
	assert.Equal(t, "near", bestMatchOf(rows, priors))
}

// Two rows of the same prior and distance: the one that explains more
// failures names the cause, whatever the failing objects are called.
// The first effect by key must not decide.
func TestBestMatchTieGoesToTheBroaderRow(t *testing.T) {
	priors := map[string]float64{"narrow": 0.7, "broad": 0.7}
	for _, names := range [][2]string{{"a", "z"}, {"z", "a"}} {
		rows := map[string]string{
			names[0] + "1": "narrow", names[0] + "2": "narrow",
			names[1] + "1": "broad", names[1] + "2": "broad",
			names[1] + "3": "broad",
		}
		assert.Equal(t, "broad", bestMatchOf(rows, priors), names)
	}
}

// A higher prior still beats a broader row.
func TestBestMatchPriorBeatsBreadth(t *testing.T) {
	priors := map[string]float64{"narrow": 0.8, "broad": 0.7}
	rows := map[string]string{"a": "narrow", "b": "broad", "c": "broad"}
	assert.Equal(t, "narrow", bestMatchOf(rows, priors))
}

// rowNamed is the propagation row of that name.
func rowNamed(t *testing.T, name string) Row {
	t.Helper()
	for _, row := range propagation {
		if row.Name == name {
			return row
		}
	}
	t.Fatalf("no row %q", name)
	return Row{}
}

// Rows of the same prior, distance and reach: the one whose effect is
// narrower names the cause. A DNS server workload that never turned
// ready is more specific than a pod failure, whichever failing object
// sorts first.
func TestBestMatchTieGoesToTheNarrowerEffect(t *testing.T) {
	workload := rowNamed(t, "cluster-dns-server-workload")
	servers := rowNamed(t, "cluster-dns-servers")
	for _, keys := range [][2]string{{"a", "z"}, {"z", "a"}} {
		c := &candidate{covers: map[inventory.EntityID]coverage{}}
		for i, row := range []Row{workload, servers} {
			id := inventory.CoreID("container", "ns", keys[i])
			c.setCover(id, coverage{
				match: rowMatch{row: row},
				link:  LinkContains,
				chain: []inventory.EntityID{id, id, id},
			})
		}
		assert.Equal(t, workload.Name, c.bestMatch().match.row.Name, keys)
	}
}
