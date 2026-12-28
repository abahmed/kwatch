// Command standbymanifests renders, from the Helm chart, what adds standby
// replicas to an install made from the release manifests:
//
//   - standby*.yaml: the objects the chart adds with standby.replicas=1, one
//     file for each release manifest;
//   - standby-patch.yaml and standby-off-patch.yaml: strategic merge patches
//     that turn the standby settings of the kwatch Deployment on and off.
//
// Run it from the repository root. It needs helm.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// variant is a release manifest and the chart values that match it.
type variant struct {
	file, base string
	values     []string
}

var variants = []variant{
	{"standby.yaml", "deploy.yaml",
		[]string{"configSecretName=kwatch"}},
	{"standby-no-secrets.yaml", "deploy-no-secrets.yaml",
		[]string{"configSecretName=kwatch", "watch.secrets=false"}},
	{"standby-full.yaml", "deploy-full.yaml",
		[]string{"rbac.mode=full"}},
}

func main() {
	out := flag.String("out", "deploy", "directory to write to")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintf(os.Stderr, "standbymanifests: %v\n", err)
		os.Exit(1)
	}
}

func run(out string) error {
	for _, v := range variants {
		docs, err := render(v.values, 1)
		if err != nil {
			return err
		}
		content, err := additions(v.base, docs)
		if err != nil {
			return err
		}
		if err := write(out, v.file, content); err != nil {
			return err
		}
	}
	return writePatches(out)
}

func write(dir, name string, content []byte) error {
	// #nosec G306 -- published release manifest
	return os.WriteFile(filepath.Join(dir, name), content, 0o644)
}

// render is the chart as one release manifest would install it, with the
// given number of standbys.
func render(values []string, standbys int) ([]object, error) {
	args := []string{"template", "kwatch", "deploy/chart",
		"--namespace", "kwatch",
		"--set", "license.instanceSecret=true",
		"--set", fmt.Sprintf("standby.replicas=%d", standbys)}
	for _, value := range values {
		args = append(args, "--set", value)
	}
	// #nosec G204 -- fixed command with values from this file
	cmd := exec.Command("helm", args...)
	cmd.Stderr = os.Stderr
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("helm template: %w", err)
	}
	return decode(data)
}
