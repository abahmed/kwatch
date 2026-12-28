package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"k8s.io/apimachinery/pkg/util/yaml"
	sigyaml "sigs.k8s.io/yaml"
)

type object = map[string]any

const (
	managedBy = "app.kubernetes.io/managed-by"
	// standbyPolicy is the name of the copy of the chart's NetworkPolicy.
	// It selects every kwatch pod, so it adds the replica port to the
	// policy of the release manifest without changing it.
	standbyPolicy = "kwatch-standby"
)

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

func metadata(doc object) object {
	m, _ := doc["metadata"].(object)
	return m
}

func name(doc object) string {
	s, _ := metadata(doc)["name"].(string)
	return s
}

// added reports whether the chart adds the object for standbys.
func added(doc object) bool {
	switch doc["kind"] {
	case "StatefulSet", "PodDisruptionBudget", "NetworkPolicy":
		return true
	case "Service":
		return name(doc) == "kwatch-standby"
	case "Secret":
		return name(doc) == "kwatch-replica-ca"
	case "Role", "RoleBinding":
		return name(doc) == "kwatch-replica-ca"
	}
	return false
}

// additions is the file beside the release manifest base.
func additions(base string, docs []object) ([]byte, error) {
	out := bytes.NewBufferString(fmt.Sprintf(
		"# Standby replicas for an install made from %s.\n"+
			"# Generated from the chart by scripts/standbymanifests; do not\n"+
			"# edit. How to add and remove them:\n"+
			"# https://docs.kwatch.dev/production-operations\n", base))
	count := 0
	for _, doc := range docs {
		if !added(doc) {
			continue
		}
		if doc["kind"] == "NetworkPolicy" {
			metadata(doc)["name"] = standbyPolicy
		}
		if labels, ok := metadata(doc)["labels"].(object); ok {
			labels[managedBy] = "kwatch.sh"
		}
		data, err := sigyaml.Marshal(doc)
		if err != nil {
			return nil, err
		}
		out.WriteString("---\n")
		out.Write(data)
		count++
	}
	if count != 7 {
		return nil, fmt.Errorf(
			"%s: the chart adds %d objects for standbys, want 7", base, count)
	}
	return out.Bytes(), nil
}
