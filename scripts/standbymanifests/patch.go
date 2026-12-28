package main

import (
	"encoding/json"
	"errors"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
	sigyaml "sigs.k8s.io/yaml"
)

const (
	patchHeader = "# Adds the standby settings to the kwatch Deployment " +
		"of a release\n# manifest. Apply it again after every apply of " +
		"that manifest:\n#   kubectl patch deployment kwatch -n kwatch \\\n" +
		"#     --patch-file standby-patch.yaml\n"
	offHeader = "# Removes what standby-patch.yaml added:\n" +
		"#   kubectl patch deployment kwatch -n kwatch \\\n" +
		"#     --patch-file standby-off-patch.yaml\n"
	generated = "# Generated from the chart by scripts/standbymanifests.\n"
)

func writePatches(out string) error {
	specs := make([][]byte, 2)
	for standbys := range specs {
		docs, err := render(variants[0].values, standbys)
		if err != nil {
			return err
		}
		if specs[standbys], err = deploymentSpec(docs); err != nil {
			return err
		}
	}
	for _, p := range []struct {
		file, header string
		from, to     []byte
	}{
		{"standby-patch.yaml", patchHeader, specs[0], specs[1]},
		{"standby-off-patch.yaml", offHeader, specs[1], specs[0]},
	} {
		content, err := patch(p.from, p.to)
		if err != nil {
			return err
		}
		content = append([]byte(p.header+generated), content...)
		if err := write(out, p.file, content); err != nil {
			return err
		}
	}
	return nil
}

// deploymentSpec is the spec of the Deployment only: labels on the object
// itself belong to whoever installed it.
func deploymentSpec(docs []object) ([]byte, error) {
	for _, doc := range docs {
		if doc["kind"] == "Deployment" {
			return json.Marshal(object{"spec": doc["spec"]})
		}
	}
	return nil, errors.New("the chart renders no Deployment")
}

func patch(from, to []byte) ([]byte, error) {
	data, err := strategicpatch.CreateTwoWayMergePatch(
		from, to, appsv1.Deployment{})
	if err != nil {
		return nil, err
	}
	doc := object{}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	dropOrder(doc)
	return sigyaml.Marshal(doc)
}

// dropOrder removes the list order directives. They name entries of the
// chart's lists, and the release manifests order theirs differently.
func dropOrder(value any) {
	switch v := value.(type) {
	case object:
		for key, child := range v {
			if strings.HasPrefix(key, "$setElementOrder/") {
				delete(v, key)
				continue
			}
			dropOrder(child)
		}
	case []any:
		for _, child := range v {
			dropOrder(child)
		}
	}
}
