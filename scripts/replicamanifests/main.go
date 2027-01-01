// Command replicamanifests renders, from the Helm chart,
// deploy/legacy-deployment-patch.yaml: the strategic merge patch that puts
// the kwatch Deployment of a v2.0 install into replica mode on this
// release's image, so the StatefulSet's pods copy its state before it is
// retired. It is the chart's migration seat (legacy-deployment.yaml) minus
// the Deployment the v2.0.0 chart renders (v2.0-deployment.yaml).
//
// Run it from the repository root. It needs helm.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

// patchFile is the name of the generated patch in the output directory.
const patchFile = "legacy-deployment-patch.yaml"

// seatValues render the seat as the release manifests install kwatch: the
// configuration from the Secret kwatch and no license Secret of the
// chart's own.
var seatValues = []string{
	"configSecretName=kwatch",
	"license.instanceSecret=true",
	"migration.legacyDeployment=true",
}

func main() {
	out := flag.String("out", "deploy", "directory to write to")
	base := flag.String("base", "scripts/replicamanifests/v2.0-deployment.yaml",
		"the v2.0 Deployment the patch starts from")
	flag.Parse()
	if err := run(*out, *base); err != nil {
		fmt.Fprintf(os.Stderr, "replicamanifests: %v\n", err)
		os.Exit(1)
	}
}

func run(out, basePath string) error {
	docs, err := render(seatValues)
	if err != nil {
		return err
	}
	seat, err := deployment(docs)
	if err != nil {
		return err
	}
	// #nosec G304 -- maintainer-selected path
	data, err := os.ReadFile(basePath)
	if err != nil {
		return err
	}
	baseDocs, err := decode(data)
	if err != nil {
		return err
	}
	base, err := deployment(baseDocs)
	if err != nil {
		return err
	}
	content, err := legacyPatch(base, seat)
	if err != nil {
		return err
	}
	// #nosec G306 -- published release manifest
	return os.WriteFile(filepath.Join(out, patchFile), content, 0o644)
}
