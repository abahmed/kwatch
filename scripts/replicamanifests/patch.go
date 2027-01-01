package main

import (
	"encoding/json"
	"errors"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
	sigyaml "sigs.k8s.io/yaml"
)

// header explains the file to whoever opens it.
const header = "" +
	"# Puts the kwatch Deployment of a v2.0 install (release manifests or\n" +
	"# chart) into replica mode on this release's image: it keeps its claim\n" +
	"# and its state while the StatefulSet's pods copy it, then it is\n" +
	"# deleted. The installer applies it while it moves an install to the\n" +
	"# StatefulSet; by hand:\n" +
	"#   kubectl -n kwatch patch deployment kwatch \\\n" +
	"#     --patch-file legacy-deployment-patch.yaml\n" +
	"# Generated from the chart by scripts/replicamanifests; do not edit.\n"

// legacyPatch is the strategic merge patch from the base Deployment to the
// seat, with the seat's image and every label of its pod, so the patched
// pod matches the StatefulSet's selector whichever selector its own
// Deployment has.
func legacyPatch(base, seat object) ([]byte, error) {
	from, err := json.Marshal(object{"spec": base["spec"]})
	if err != nil {
		return nil, err
	}
	to, err := json.Marshal(object{"spec": seat["spec"]})
	if err != nil {
		return nil, err
	}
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
	if child(doc, "spec", "selector") != nil {
		return nil, errors.New("the seat changes the immutable selector")
	}
	if err := pinPod(doc, seat); err != nil {
		return nil, err
	}
	out, err := sigyaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return append([]byte(header), out...), nil
}

// pinPod puts the seat's pod labels and the image of its first container
// into the patch, changed or not.
func pinPod(doc, seat object) error {
	labels := child(seat, "spec", "template", "metadata", "labels")
	containers, _ := child(seat, "spec", "template", "spec",
		"containers").([]any)
	if labels == nil || len(containers) == 0 {
		return errors.New("the seat has no pod labels or container")
	}
	first, _ := containers[0].(object)
	template := ensure(ensure(doc, "spec"), "template")
	ensure(template, "metadata")["labels"] = labels
	pod := ensure(template, "spec")
	list, _ := pod["containers"].([]any)
	for _, item := range list {
		if c, ok := item.(object); ok && c["name"] == first["name"] {
			c["image"] = first["image"]
			return nil
		}
	}
	pod["containers"] = append(list,
		object{"name": first["name"], "image": first["image"]})
	return nil
}

func child(o any, keys ...string) any {
	for _, key := range keys {
		m, ok := o.(object)
		if !ok {
			return nil
		}
		o = m[key]
	}
	return o
}

func ensure(o object, key string) object {
	m, ok := o[key].(object)
	if !ok {
		m = object{}
		o[key] = m
	}
	return m
}

// dropOrder removes the list order directives. They name entries of the
// chart's lists, and the release manifests order theirs differently.
func dropOrder(value any) {
	switch v := value.(type) {
	case object:
		for key, item := range v {
			if strings.HasPrefix(key, "$setElementOrder/") {
				delete(v, key)
				continue
			}
			dropOrder(item)
		}
	case []any:
		for _, item := range v {
			dropOrder(item)
		}
	}
}
