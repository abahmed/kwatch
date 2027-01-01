//go:build e2e

package scenarios

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"
)

// manifestDoc is one document of a multi-document manifest, kept as it is
// written so a filtered copy applies exactly what the file says.
type manifestDoc struct {
	Kind string
	Name string
	Raw  []byte
}

// readManifest splits a manifest into its documents and skips the empty
// ones.
func readManifest(path string) ([]manifestDoc, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(data)))
	var docs []manifestDoc
	for {
		raw, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		var head struct {
			Kind     string `json:"kind"`
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
		}
		if err := yaml.Unmarshal(raw, &head); err != nil {
			return nil, fmt.Errorf("decode %s: %w", path, err)
		}
		if head.Kind != "" {
			docs = append(docs, manifestDoc{
				Kind: head.Kind, Name: head.Metadata.Name, Raw: raw,
			})
		}
	}
}

// writeManifest writes the documents that keep accepts to dir/name and
// returns the path.
func writeManifest(
	dir, name string, docs []manifestDoc, keep func(manifestDoc) bool,
) (string, error) {
	var out bytes.Buffer
	for _, doc := range docs {
		if keep(doc) {
			out.WriteString("---\n")
			out.Write(bytes.TrimSpace(doc.Raw))
			out.WriteString("\n")
		}
	}
	path := filepath.Join(dir, name)
	return path, os.WriteFile(path, out.Bytes(), 0o600)
}

// manifestStatefulSet decodes the StatefulSet of a manifest.
func manifestStatefulSet(docs []manifestDoc) (*appsv1.StatefulSet, error) {
	for _, doc := range docs {
		if doc.Kind != "StatefulSet" {
			continue
		}
		var set appsv1.StatefulSet
		if err := yaml.Unmarshal(doc.Raw, &set); err != nil {
			return nil, err
		}
		return &set, nil
	}
	return nil, errors.New("the manifest has no StatefulSet")
}

// testOptions is what the run set on the Kwatch Pods beyond the manifest:
// environment such as KWATCH_EDITION_OVERRIDE, which the licensetest image
// needs to watch without a key, the shortened repair thresholds (which
// replace the manifest's values) and any extra arguments.
type testOptions struct {
	env  []string // NAME=value
	args []string
}

// liveTestOptions compares the running StatefulSet with the manifest's:
// every plain environment value the manifest does not set or sets to
// another value, and the arguments.
func liveTestOptions(live, manifest *appsv1.StatefulSet) testOptions {
	running := kwatchContainer(live.Spec.Template.Spec.Containers)
	declared := kwatchContainer(manifest.Spec.Template.Spec.Containers)
	if running == nil {
		return testOptions{}
	}
	known := map[string]corev1.EnvVar{}
	if declared != nil {
		for _, env := range declared.Env {
			known[env.Name] = env
		}
	}
	options := testOptions{args: running.Args}
	for _, env := range running.Env {
		want, ok := known[env.Name]
		if env.ValueFrom == nil &&
			(!ok || want.ValueFrom != nil || want.Value != env.Value) {
			options.env = append(options.env, env.Name+"="+env.Value)
		}
	}
	return options
}

func kwatchContainer(containers []corev1.Container) *corev1.Container {
	for i := range containers {
		if containers[i].Name == "kwatch" {
			return &containers[i]
		}
	}
	return nil
}

// optionCommands are the kubectl commands that put options on a workload
// such as "deployment/kwatch".
func optionCommands(
	target, namespace string, options testOptions,
) ([][]string, error) {
	var commands [][]string
	if len(options.env) > 0 {
		command := []string{"set", "env", target, "-n", namespace,
			"-c", "kwatch"}
		commands = append(commands, append(command, options.env...))
	}
	if len(options.args) > 0 {
		patch, err := json.Marshal([]map[string]any{{
			"op":    "add",
			"path":  "/spec/template/spec/containers/0/args",
			"value": options.args,
		}})
		if err != nil {
			return nil, err
		}
		commands = append(commands, []string{"patch", target,
			"-n", namespace, "--type", "json", "-p", string(patch)})
	}
	return commands, nil
}

// legacySeatPatch returns legacy-deployment-patch.yaml with the kwatch
// container on image, as JSON that kubectl accepts as a strategic merge
// patch. The release file names the release image; the run has its own.
func legacySeatPatch(path, image string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	var patch map[string]any
	if err := yaml.Unmarshal(data, &patch); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	podSpec := child(child(child(patch, "spec"), "template"), "spec")
	containers, _ := podSpec["containers"].([]any)
	var kwatch map[string]any
	for _, item := range containers {
		if c, ok := item.(map[string]any); ok && c["name"] == "kwatch" {
			kwatch = c
		}
	}
	if kwatch == nil {
		kwatch = map[string]any{"name": "kwatch"}
		containers = append(containers, kwatch)
	}
	kwatch["image"] = image
	kwatch["imagePullPolicy"] = string(corev1.PullNever)
	podSpec["containers"] = containers
	return json.Marshal(patch)
}

// child returns m[key] as a map, adding an empty one when it is missing.
func child(m map[string]any, key string) map[string]any {
	if next, ok := m[key].(map[string]any); ok {
		return next
	}
	next := map[string]any{}
	m[key] = next
	return next
}
