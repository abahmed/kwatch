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
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/strategicpatch"
	sigyaml "sigs.k8s.io/yaml"
)

const legacyPatchFile = "legacy-deployment-patch.yaml"

// The v2.0 release manifests (testdata/v2.0) and the manifest of this
// release that replaces each.
var legacyManifests = map[string]string{
	"deploy.yaml":            "deploy.yaml",
	"deploy-no-secrets.yaml": "deploy-no-secrets.yaml",
	"deploy-full.yaml":       "deploy-full.yaml",
}

// The legacy patch is generated from the chart, like deploy-full.yaml.
func TestLegacyPatchMatchesChart(t *testing.T) {
	if _, err := exec.LookPath("helm"); err != nil {
		t.Skip("helm is not installed")
	}
	root := repositoryRoot(t)
	out := t.TempDir()
	cmd := exec.Command("go", "run", "./scripts/replicamanifests",
		"-out", out)
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generate: %v\n%s", err, output)
	}
	want := patchBody(t, filepath.Join(out, legacyPatchFile))
	got := patchBody(t, filepath.Join(root, "deploy", legacyPatchFile))
	if !reflect.DeepEqual(got, want) {
		t.Errorf("deploy/%s is stale; run "+
			"go run ./scripts/replicamanifests", legacyPatchFile)
	}
}

func patchBody(t *testing.T, path string) map[string]interface{} {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]interface{}
	if err := sigyaml.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// The patch turns the Deployment of each v2.0 release manifest, with or
// without the v2.0 standby patch, into a pod of this release in replica
// mode: the StatefulSet's pod plus the two v2.0 variables, on its own
// claim and selector.
func TestLegacyPatchFitsTheReleaseManifests(t *testing.T) {
	for old, current := range legacyManifests {
		plain := deploymentOf(t, "testdata/v2.0/"+old)
		withStandby := patched(t, plain, "testdata/v2.0/standby-patch.yaml")
		for name, deployment := range map[string]appsv1.Deployment{
			old: plain, old + " with standbys": withStandby,
		} {
			t.Run(name, func(t *testing.T) {
				assertLegacyPatch(t, deployment, current)
			})
		}
	}
}

func assertLegacyPatch(
	t *testing.T, before appsv1.Deployment, current string,
) {
	t.Helper()
	after := patched(t, before, "../../deploy/"+legacyPatchFile)
	set := statefulSetOf(t, "../../deploy/"+current)
	if !reflect.DeepEqual(after.Spec.Selector, before.Spec.Selector) ||
		!reflect.DeepEqual(after.Spec.Template.Spec.Volumes,
			before.Spec.Template.Spec.Volumes) {
		t.Error("the patch changed the selector or the volumes")
	}
	for key, value := range set.Spec.Selector.MatchLabels {
		if after.Spec.Template.Labels[key] != value {
			t.Errorf("the pod lacks the StatefulSet's label %s", key)
		}
	}
	pod, want := after.Spec.Template.Spec, set.Spec.Template.Spec
	if pod.Containers[0].Image != want.Containers[0].Image {
		t.Errorf("image = %s, want %s", pod.Containers[0].Image,
			want.Containers[0].Image)
	}
	if *pod.TerminationGracePeriodSeconds !=
		*want.TerminationGracePeriodSeconds {
		t.Errorf("grace = %d, want %d", *pod.TerminationGracePeriodSeconds,
			*want.TerminationGracePeriodSeconds)
	}
	if !hasPort(pod, "replica", 8063) {
		t.Error("the pod does not serve the replica port")
	}
	assertLegacyEnv(t, podEnv(pod), podEnv(want))
}

func assertLegacyEnv(t *testing.T, got, want map[string]string) {
	t.Helper()
	if got["KWATCH_STANDBY"] != "false" || got["KWATCH_STANDBYS"] != "1" {
		t.Errorf("KWATCH_STANDBY = %q, KWATCH_STANDBYS = %q; want the "+
			"first pod with one standby", got["KWATCH_STANDBY"],
			got["KWATCH_STANDBYS"])
	}
	delete(got, "KWATCH_STANDBY")
	delete(got, "KWATCH_STANDBYS")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env = %v, want the StatefulSet's %v", got, want)
	}
}

func hasPort(pod corev1.PodSpec, name string, port int32) bool {
	for _, p := range pod.Containers[0].Ports {
		if p.Name == name && p.ContainerPort == port {
			return true
		}
	}
	return false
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

func statefulSetOf(t *testing.T, path string) appsv1.StatefulSet {
	t.Helper()
	doc := findManifestKind(t, readManifestFile(t, path), "StatefulSet")
	var out appsv1.StatefulSet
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
