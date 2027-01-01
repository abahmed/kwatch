package architecture

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/accesscatalog"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

func TestAccessCatalogIsUpToDate(t *testing.T) {
	path := filepath.Join(repositoryRoot(t), "deploy", "access.tsv")
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != accesscatalog.Render() {
		t.Fatal("deploy/access.tsv is stale; run: " +
			"go run ./cmd/accesscatalog -output deploy/access.tsv")
	}
}

func rowGrant(r accesscatalog.Row) grant {
	if strings.HasPrefix(r.Resource, "/") {
		return grant{url: r.Resource, verb: r.Verb}
	}
	return grant{r.Namespace, r.Group, r.Resource, "", r.Verb, r.Name}
}

func TestAccessCatalogMatchesDeployManifest(t *testing.T) {
	path := filepath.Join(repositoryRoot(t), "deploy", "deploy.yaml")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	grants := manifestGrants(t, decodeManifestDocuments(t, file),
		accesscatalog.Namespace)
	rows := map[grant]accesscatalog.Row{}
	for _, row := range accesscatalog.Rows() {
		rows[rowGrant(row)] = row
	}
	var problems []string
	for g := range rows {
		if !grants[g] {
			problems = append(problems, "catalog row not granted: "+
				describe(g))
		}
	}
	for g := range grants {
		if _, ok := rows[g]; !ok {
			problems = append(problems, "grant not in catalog: "+
				describe(g))
		}
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

func TestAccessCatalogToolKindsAreOptional(t *testing.T) {
	rows := map[grant]accesscatalog.Row{}
	for _, row := range accesscatalog.Rows() {
		rows[rowGrant(row)] = row
	}
	for _, r := range kube.ToolResources() {
		for _, verb := range []string{"list", "watch"} {
			row, ok := rows[grant{"", r.Group, r.Name, "", verb, ""}]
			if !ok {
				t.Errorf("tool kind %s/%s %s is not in the catalog",
					r.Group, r.Name, verb)
			} else if row.Required {
				t.Errorf("tool kind %s/%s must not be required",
					r.Group, r.Name)
			}
		}
	}
}

func describe(g grant) string {
	if g.url != "" {
		return g.verb + " " + g.url
	}
	return g.verb + " " + g.group + "/" + g.resource + " ns=" +
		g.namespace + " name=" + g.name
}

// deploy/deploy-full.yaml is the chart rendered with rbac.mode=full. It
// is compared as parsed objects, so a Helm version that prints the same
// manifest differently does not matter.
func TestDeployFullMatchesChart(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	out, err := exec.Command("helm", "template", "kwatch",
		"../../deploy/chart", "--namespace", "kwatch",
		"--set", "rbac.mode=full",
		"--set", "license.instanceSecret=true",
		"--set", "replicas=null").CombinedOutput()
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, out)
	}
	want := decodeManifestDocuments(t, bytes.NewReader(out))
	path := filepath.Join(repositoryRoot(t), "deploy", "deploy-full.yaml")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got := decodeManifestDocuments(t, file)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("deploy/deploy-full.yaml is stale; run " +
			"./scripts/render-deploy-full.sh")
	}
}
