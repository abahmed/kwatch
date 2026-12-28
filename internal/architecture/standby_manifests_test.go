package architecture

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
	sigyaml "sigs.k8s.io/yaml"
)

var standbyFiles = map[string]string{
	"deploy.yaml":            "standby.yaml",
	"deploy-no-secrets.yaml": "standby-no-secrets.yaml",
	"deploy-full.yaml":       "standby-full.yaml",
}

// The standby files are generated from the chart, like deploy-full.yaml.
func TestStandbyManifestsMatchChart(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	root := repositoryRoot(t)
	out := t.TempDir()
	cmd := exec.Command("go", "run", "./scripts/standbymanifests",
		"-out", out)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate: %v\n%s", err, output)
	}
	names := []string{"standby-patch.yaml", "standby-off-patch.yaml"}
	for _, name := range standbyFiles {
		names = append(names, name)
	}
	for _, name := range names {
		want := yamlObjects(t, filepath.Join(out, name))
		got := yamlObjects(t, filepath.Join(root, "deploy", name))
		if !reflect.DeepEqual(got, want) {
			t.Errorf("deploy/%s is stale; run "+
				"go run ./scripts/standbymanifests", name)
		}
	}
}

func yamlObjects(t *testing.T, path string) []unstructured.Unstructured {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// A patch has no kind, so it cannot be decoded as an object.
	if filepath.Base(path) == "standby-patch.yaml" ||
		filepath.Base(path) == "standby-off-patch.yaml" {
		var body map[string]interface{}
		if err := sigyaml.Unmarshal(data, &body); err != nil {
			t.Fatal(err)
		}
		return []unstructured.Unstructured{{Object: body}}
	}
	return readManifestFile(t, path)
}

// Turning standbys on for a release manifest gives the first pod what the
// standbys have, and turning them off gives back the manifest's Deployment.
func TestStandbyPatchesFitTheReleaseManifests(t *testing.T) {
	for base, file := range standbyFiles {
		t.Run(base, func(t *testing.T) {
			assertStandbyPatches(t, base, file)
		})
	}
}

func assertStandbyPatches(t *testing.T, base, file string) {
	t.Helper()
	plain := deploymentOf(t, "../../deploy/"+base)
	on := patched(t, plain, "../../deploy/standby-patch.yaml")
	off := patched(t, on, "../../deploy/standby-off-patch.yaml")
	if !reflect.DeepEqual(off.Spec, plain.Spec) {
		t.Errorf("off patch does not give back %s", base)
	}
	var set appsv1.StatefulSet
	doc := findManifestKind(t,
		readManifestFile(t, "../../deploy/"+file), "StatefulSet")
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(
		doc.Object, &set); err != nil {
		t.Fatal(err)
	}
	first := on.Spec.Template.Spec
	standby := set.Spec.Template.Spec
	want, got := podEnv(first), podEnv(standby)
	want["KWATCH_STANDBY"] = "true"
	// The release manifests leave these to kwatch's own defaults.
	for _, name := range []string{"KWATCH_CRD_ENABLED",
		"KWATCH_DASHBOARD_ENABLED", "KWATCH_DASHBOARD_TRUSTED_PROXIES",
		"KWATCH_FLIGHT_TEXT"} {
		if _, ok := want[name]; !ok {
			delete(got, name)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("standby env = %v, want %v", got, want)
	}
	if standby.Containers[0].Image != first.Containers[0].Image {
		t.Error("standby and first pod images differ")
	}
	if !reflect.DeepEqual(standby.Containers[0].Resources,
		first.Containers[0].Resources) {
		t.Error("standby and first pod resources differ")
	}
	if set.Spec.Template.Labels["kwatch.dev/replica-of"] !=
		on.Spec.Template.Labels["kwatch.dev/replica-of"] {
		t.Error("the pods do not share the replica-of label")
	}
}

func podEnv(pod corev1.PodSpec) map[string]string {
	out := map[string]string{}
	for _, env := range pod.Containers[0].Env {
		value := env.Value
		if env.ValueFrom != nil {
			data, _ := json.Marshal(env.ValueFrom)
			value = string(data)
		}
		out[env.Name] = value
	}
	return out
}

func deploymentOf(t *testing.T, path string) appsv1.Deployment {
	t.Helper()
	doc := findManifestKind(t, readManifestFile(t, path), "Deployment")
	var out appsv1.Deployment
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(
		doc.Object, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func patched(
	t *testing.T, deployment appsv1.Deployment, patchFile string,
) appsv1.Deployment {
	t.Helper()
	original, err := json.Marshal(deployment)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(patchFile)
	if err != nil {
		t.Fatal(err)
	}
	change, err := sigyaml.YAMLToJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	result, err := strategicpatch.StrategicMergePatch(
		original, change, appsv1.Deployment{})
	if err != nil {
		t.Fatal(err)
	}
	var out appsv1.Deployment
	if err := json.Unmarshal(result, &out); err != nil {
		t.Fatal(err)
	}
	return out
}
