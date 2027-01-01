package accesscatalog

import (
	"sort"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rbac"
)

// Header opens the file; the installer skips comment lines and the
// column line.
const Header = "# kwatch access catalog v1\n" +
	"group\tresource\tverb\tnamespace\tname\trequired\n"

// Namespace, Lease and StatefulSet are the defaults of deploy/deploy.yaml.
const (
	Namespace   = "kwatch"
	Lease       = "kwatch-leader"
	StatefulSet = "kwatch"
)

// Secrets kwatch reads and updates by name in its own namespace.
var ownSecrets = []string{
	"kwatch-license-instance", "kwatch-digest-key", "kwatch-state-key",
	"kwatch-replica-ca",
}

// Row is one permission: a line of the file.
type Row struct {
	Group, Resource, Verb, Namespace, Name string
	Required                               bool
}

// Rows are the permissions kwatch needs, sorted. The sources and the
// install-namespace grants come from the RBAC audit's checks; tool kinds
// are list and watch and never required.
func Rows() []Row {
	checks := rbac.Checks(Namespace, Lease, true)
	for _, secret := range ownSecrets {
		checks = append(checks,
			rbac.LicenseChecks(Namespace, secret)...)
	}
	// The replicas read their StatefulSet, label their pods and repair a
	// stuck standby, all by name (deploy.yaml turns the repairs on).
	checks = append(checks,
		rbac.ReplicaChecks(Namespace, StatefulSet, true)...)
	checks = append(checks, kube.Access{Resource: kube.Resource{
		Group: "authorization.k8s.io", Name: "selfsubjectaccessreviews"},
		Verb: "create", Required: true})
	// The one Event kwatch writes, in its own namespace only: no alert
	// destination is configured (internal/app/provider_event.go).
	checks = append(checks, kube.Access{Resource: kube.Resource{
		Name: "events"}, Verb: "create", Namespace: Namespace})
	rows := map[Row]bool{}
	for _, a := range checks {
		rows[fromAccess(a)] = true
	}
	for _, r := range kube.ToolResources() {
		for _, verb := range []string{"list", "watch"} {
			add(rows, Row{Group: r.Group, Resource: r.Name, Verb: verb})
		}
	}
	for _, e := range kube.CoverageCatalog() {
		if customGroups[e.Group] {
			for _, verb := range []string{"list", "watch"} {
				add(rows, Row{Group: e.Group, Resource: e.Resource,
					Verb: verb})
			}
		}
	}
	return sorted(rows)
}

// customGroups are read for status enrichment when installed.
var customGroups = map[string]bool{
	"snapshot.storage.k8s.io":   true,
	"gateway.networking.k8s.io": true,
}

// add keeps the required flag when a row is seen both ways.
func add(rows map[Row]bool, row Row) {
	required := row
	required.Required = true
	if !rows[required] {
		rows[row] = true
	}
}

func fromAccess(a kube.Access) Row {
	row := Row{Group: a.Resource.Group, Resource: a.Resource.Name,
		Verb: a.Verb, Namespace: a.Namespace, Name: a.Name,
		Required: a.Required}
	if a.NonResourceURL != "" {
		row.Resource = a.NonResourceURL
	}
	return row
}

func sorted(set map[Row]bool) []Row {
	rows := make([]Row, 0, len(set))
	for row := range set {
		rows = append(rows, row)
	}
	// A required row hides the optional twin.
	keep := rows[:0]
	for _, row := range rows {
		twin := row
		twin.Required = true
		if row.Required || !set[twin] {
			keep = append(keep, row)
		}
	}
	sort.Slice(keep, func(i, j int) bool {
		return keep[i].line() < keep[j].line()
	})
	return keep
}

func (r Row) line() string {
	return strings.Join([]string{r.Group, r.Resource, r.Verb, r.Namespace,
		r.Name, strconv.FormatBool(r.Required)}, "\t")
}

// Render is the content of deploy/access.tsv.
func Render() string {
	var b strings.Builder
	b.WriteString(Header)
	for _, row := range Rows() {
		b.WriteString(row.line())
		b.WriteByte('\n')
	}
	return b.String()
}
