package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"

	"k8s.io/apimachinery/pkg/util/yaml"
)

type object = map[string]any

// render is the chart as the release manifests install it, with the
// given values.
func render(values []string) ([]object, error) {
	args := []string{"template", "kwatch", "deploy/chart",
		"--namespace", "kwatch"}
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

func decode(data []byte) ([]object, error) {
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	var docs []object
	for {
		doc := object{}
		err := decoder.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return docs, nil
		}
		if err != nil {
			return nil, err
		}
		if len(doc) > 0 {
			docs = append(docs, doc)
		}
	}
}

// deployment is the one Deployment among docs.
func deployment(docs []object) (object, error) {
	var found object
	for _, doc := range docs {
		if doc["kind"] != "Deployment" {
			continue
		}
		if found != nil {
			return nil, errors.New("more than one Deployment")
		}
		found = doc
	}
	if found == nil {
		return nil, errors.New("no Deployment")
	}
	return found, nil
}
