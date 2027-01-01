package architecture

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
)

func TestRawManifestsAreValidYAML(t *testing.T) {
	root := repositoryRoot(t)
	paths, err := filepath.Glob(filepath.Join(root, "deploy", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no raw deployment manifests found")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			contents, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer contents.Close()
			documents := decodeManifestDocuments(t, contents)
			if len(documents) == 0 {
				t.Fatal("manifest contains no Kubernetes documents")
			}
		})
	}
}

func TestRawStatefulSetHasProductionShape(t *testing.T) {
	path := filepath.Join(repositoryRoot(t), "deploy", "deploy.yaml")
	documents := readManifestFile(t, path)
	set := findManifestKind(t, documents, "StatefulSet")
	findManifestKind(t, documents, "PodDisruptionBudget")
	for _, document := range documents {
		switch document.GetKind() {
		case "Deployment", "PersistentVolumeClaim":
			t.Fatalf("the raw manifest has a %s; the StatefulSet "+
				"holds the state", document.GetKind())
		case "Role":
			if document.GetName() == "kwatch-configmap-manager" {
				t.Fatal("state lives on disk; no ConfigMap write access")
			}
		}
	}
	// No replica count (kubectl scale survives kubectl apply) and no
	// storage class (the cluster default).
	if _, found, _ := unstructured.NestedFieldNoCopy(
		set.Object, "spec", "replicas"); found {
		t.Fatal("the raw StatefulSet must not set replicas")
	}
	assertStatefulSetShape(t, set)
	templates, _, _ := unstructured.NestedSlice(set.Object,
		"spec", "volumeClaimTemplates")
	if len(templates) != 1 {
		t.Fatalf("claim templates = %d, want 1", len(templates))
	}
	claim := templates[0].(map[string]interface{})
	if _, found, _ := unstructured.NestedString(claim,
		"spec", "storageClassName"); found {
		t.Fatal("the raw claim must use the default StorageClass")
	}
	if !hasRole(documents, "kwatch-leader-election") {
		t.Fatal("raw manifest is missing the Lease lock RBAC")
	}
}

func hasRole(documents []unstructured.Unstructured, name string) bool {
	for _, document := range documents {
		if document.GetKind() == "Role" && document.GetName() == name {
			return true
		}
	}
	return false
}

// assertStatefulSetShape checks what the raw manifest and the chart share:
// parallel pods, a claim each that outlives a scale-down, the probes and the
// grace that covers the handover.
func assertStatefulSetShape(t *testing.T, set *unstructured.Unstructured) {
	t.Helper()
	policy, _, _ := unstructured.NestedString(set.Object,
		"spec", "podManagementPolicy")
	scaled, _, _ := unstructured.NestedString(set.Object, "spec",
		"persistentVolumeClaimRetentionPolicy", "whenScaled")
	if policy != "Parallel" || scaled != "Retain" {
		t.Fatalf("podManagementPolicy %q, whenScaled %q; want "+
			"Parallel, Retain", policy, scaled)
	}
	grace, _, _ := unstructured.NestedFieldNoCopy(set.Object,
		"spec", "template", "spec", "terminationGracePeriodSeconds")
	if fmt.Sprint(grace) != "150" {
		t.Fatalf("grace = %v, want 150 (60 to stop, 90 to hand over)",
			grace)
	}
	assertField(t, set, "spec", "template", "spec", "securityContext")
	assertField(t, set, "spec", "template", "spec", "tolerations")
	assertField(t, set, "spec", "template", "spec",
		"topologySpreadConstraints")
	containers, _, _ := unstructured.NestedSlice(
		set.Object, "spec", "template", "spec", "containers",
	)
	if len(containers) == 0 {
		t.Fatal("the StatefulSet has no containers")
	}
	container, ok := containers[0].(map[string]interface{})
	if !ok {
		t.Fatal("the StatefulSet container has unexpected shape")
	}
	assertProbePath(t, container, "livenessProbe", "/healthz")
	assertProbePath(t, container, "readinessProbe", "/availabilityz")
}

func TestHelmDefaultMatchesRawStatefulSetSafety(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is unavailable")
	}
	root := repositoryRoot(t)
	raw := readManifestFile(t, filepath.Join(root, "deploy", "deploy.yaml"))
	// Released as kwatch in kwatch, like the raw manifest, so the names
	// and labels match too.
	rendered := renderHelmAs(t, "kwatch",
		filepath.Join(root, "deploy", "chart"), "--namespace", "kwatch")
	rawSet := findManifestKind(t, raw, "StatefulSet")
	chartSet := findManifestKind(t, rendered, "StatefulSet")
	for _, field := range [][]string{
		{"spec", "podManagementPolicy"},
		{"spec", "minReadySeconds"},
		{"spec", "updateStrategy", "type"},
		{"spec", "persistentVolumeClaimRetentionPolicy"},
		{"spec", "selector"},
		{"spec", "serviceName"},
		{"spec", "template", "metadata", "labels"},
		{"spec", "template", "spec", "terminationGracePeriodSeconds"},
		{"spec", "template", "spec", "securityContext"},
		{"spec", "template", "spec", "tolerations"},
		{"spec", "template", "spec", "topologySpreadConstraints"},
	} {
		compareManifestField(t, rawSet, chartSet, field...)
	}
	compareContainerProbe(t, rawSet, chartSet, "livenessProbe")
	compareContainerProbe(t, rawSet, chartSet, "readinessProbe")
}

// The chart's default is one StatefulSet with one pod, a claim of its own
// and a PodDisruptionBudget that lets a drain evict it; no Deployment.
func TestHelmDefaultIsOneStatefulSetWithState(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is unavailable")
	}
	root := repositoryRoot(t)
	rendered := renderHelm(t, filepath.Join(root, "deploy", "chart"))
	set := findManifestKind(t, rendered, "StatefulSet")
	replicas, _, _ := unstructured.NestedFieldNoCopy(set.Object,
		"spec", "replicas")
	if fmt.Sprint(replicas) != "1" {
		t.Fatalf("replicas = %v, want 1", replicas)
	}
	assertStatefulSetShape(t, set)
	assertField(t, set, "spec", "volumeClaimTemplates")
	budget := findManifestKind(t, rendered, "PodDisruptionBudget")
	unavailable, _, _ := unstructured.NestedFieldNoCopy(budget.Object,
		"spec", "maxUnavailable")
	if fmt.Sprint(unavailable) != "1" {
		t.Fatalf("maxUnavailable = %v, want 1", unavailable)
	}
	for _, document := range rendered {
		switch document.GetKind() {
		case "Deployment", "PersistentVolumeClaim":
			t.Fatalf("the default render has a %s", document.GetKind())
		}
	}
}

func readManifestFile(t *testing.T, path string) []unstructured.Unstructured {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	return decodeManifestDocuments(t, file)
}

func renderHelm(
	t *testing.T,
	chart string,
	args ...string,
) []unstructured.Unstructured {
	t.Helper()
	return renderHelmAs(t, "architecture", chart, args...)
}

// renderHelmAs renders the chart as the given release.
func renderHelmAs(
	t *testing.T,
	release, chart string,
	args ...string,
) []unstructured.Unstructured {
	t.Helper()
	commandArgs := []string{"template", release, chart,
		"--set", "license.instanceSecret=true"}
	commandArgs = append(commandArgs, args...)
	output, err := exec.Command("helm", commandArgs...).CombinedOutput()
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, output)
	}
	return decodeManifestDocuments(t, bytes.NewReader(output))
}

func findManifestKind(
	t *testing.T,
	documents []unstructured.Unstructured,
	kind string,
) *unstructured.Unstructured {
	t.Helper()
	for index := range documents {
		if documents[index].GetKind() == kind {
			return &documents[index]
		}
	}
	t.Fatalf("manifest is missing %s", kind)
	return nil
}

func compareManifestField(
	t *testing.T,
	left *unstructured.Unstructured,
	right *unstructured.Unstructured,
	fields ...string,
) {
	t.Helper()
	leftValue, leftFound, leftErr := unstructured.NestedFieldNoCopy(
		left.Object, fields...,
	)
	rightValue, rightFound, rightErr := unstructured.NestedFieldNoCopy(
		right.Object, fields...,
	)
	if leftErr != nil || rightErr != nil || !leftFound || !rightFound {
		t.Fatalf("manifest field %v is missing", fields)
	}
	if fmt.Sprint(leftValue) != fmt.Sprint(rightValue) {
		t.Fatalf("manifest field %v differs: %v != %v", fields,
			leftValue, rightValue)
	}
}

func compareContainerProbe(
	t *testing.T,
	left *unstructured.Unstructured,
	right *unstructured.Unstructured,
	probe string,
) {
	t.Helper()
	leftContainers, _, _ := unstructured.NestedSlice(
		left.Object, "spec", "template", "spec", "containers",
	)
	rightContainers, _, _ := unstructured.NestedSlice(
		right.Object, "spec", "template", "spec", "containers",
	)
	leftContainer := leftContainers[0].(map[string]interface{})
	rightContainer := rightContainers[0].(map[string]interface{})
	leftPath, _, _ := unstructured.NestedString(
		leftContainer, probe, "httpGet", "path",
	)
	rightPath, _, _ := unstructured.NestedString(
		rightContainer, probe, "httpGet", "path",
	)
	if leftPath != rightPath {
		t.Fatalf("%s path differs: %q != %q", probe, leftPath, rightPath)
	}
}

func assertProbePath(
	t *testing.T,
	container map[string]interface{},
	probe, want string,
) {
	t.Helper()
	path, found, err := unstructured.NestedString(
		container, probe, "httpGet", "path",
	)
	if err != nil || !found || path != want {
		t.Fatalf("%s path = %q, want %q", probe, path, want)
	}
}

func decodeManifestDocuments(
	t *testing.T,
	reader io.Reader,
) []unstructured.Unstructured {
	t.Helper()
	decoder := utilyaml.NewYAMLOrJSONDecoder(reader, 4096)
	var documents []unstructured.Unstructured
	for {
		var document map[string]interface{}
		if err := decoder.Decode(&document); err != nil {
			if err == io.EOF {
				break
			}
			t.Fatalf("invalid YAML: %v", err)
		}
		if len(document) > 0 {
			documents = append(documents,
				unstructured.Unstructured{Object: document})
		}
	}
	return documents
}

func assertField(
	t *testing.T,
	document *unstructured.Unstructured,
	fields ...string,
) {
	t.Helper()
	value, found, err := unstructured.NestedFieldNoCopy(
		document.Object, fields...,
	)
	if err != nil || !found || value == nil {
		t.Fatalf("manifest is missing %s: %v", fmt.Sprint(fields), err)
	}
}
