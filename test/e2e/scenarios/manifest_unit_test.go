//go:build e2e

package scenarios

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
)

func setWithEnv(env ...corev1.EnvVar) *appsv1.StatefulSet {
	set := &appsv1.StatefulSet{}
	set.Spec.Template.Spec.Containers = []corev1.Container{
		{Name: "kwatch", Env: env},
	}
	return set
}

func TestLiveTestOptionsCarriesWhatTheRunChanged(t *testing.T) {
	declared := setWithEnv(
		corev1.EnvVar{Name: "KEPT", Value: "1"},
		corev1.EnvVar{Name: "CHANGED", Value: "10m"},
	)
	live := setWithEnv(
		corev1.EnvVar{Name: "KEPT", Value: "1"},
		corev1.EnvVar{Name: "CHANGED", Value: "1m"},
		corev1.EnvVar{Name: "ADDED", Value: "pro"},
		corev1.EnvVar{Name: "FROM_FIELD",
			ValueFrom: &corev1.EnvVarSource{}},
	)
	live.Spec.Template.Spec.Containers[0].Args = []string{"-v=4"}
	options := liveTestOptions(live, declared)
	want := []string{"CHANGED=1m", "ADDED=pro"}
	if !slices.Equal(options.env, want) {
		t.Fatalf("env = %v, want %v", options.env, want)
	}
	if !slices.Equal(options.args, []string{"-v=4"}) {
		t.Fatalf("args = %v", options.args)
	}
}

func TestOptionCommandsSetEnvAndArgs(t *testing.T) {
	commands, err := optionCommands("statefulset/kwatch", "kwatch",
		testOptions{env: []string{"A=1"}, args: []string{"-v=4"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(commands) != 2 || commands[0][0] != "set" ||
		commands[0][len(commands[0])-1] != "A=1" ||
		commands[1][0] != "patch" {
		t.Fatalf("commands = %q", commands)
	}
	none, err := optionCommands("statefulset/kwatch", "kwatch",
		testOptions{})
	if err != nil || len(none) != 0 {
		t.Fatalf("no options gave %q, %v", none, err)
	}
}

func TestLegacySeatPatchUsesTheRunImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "patch.yaml")
	patch := "spec:\n  template:\n    spec:\n      containers:\n" +
		"      - name: kwatch\n        image: example/kwatch:v9\n" +
		"        env:\n        - name: A\n          value: \"1\"\n"
	if err := os.WriteFile(path, []byte(patch), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := legacySeatPatch(path, "kwatch:e2e")
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Spec struct {
			Template struct {
				Spec corev1.PodSpec `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	containers := got.Spec.Template.Spec.Containers
	if len(containers) != 1 || containers[0].Image != "kwatch:e2e" ||
		containers[0].ImagePullPolicy != corev1.PullNever ||
		len(containers[0].Env) != 1 {
		t.Fatalf("patched containers = %+v", containers)
	}
}

func TestWriteManifestKeepsOnlyTheChosenKinds(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "deploy.yaml")
	manifest := "# comment\napiVersion: v1\nkind: Namespace\n" +
		"metadata:\n  name: kwatch\n---\napiVersion: apps/v1\n" +
		"kind: StatefulSet\nmetadata:\n  name: kwatch\n---\n"
	if err := os.WriteFile(source, []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	docs, err := readManifest(source)
	if err != nil || len(docs) != 2 {
		t.Fatalf("read %d documents, %v", len(docs), err)
	}
	path, err := writeManifest(dir, "out.yaml", docs,
		func(doc manifestDoc) bool { return doc.Kind != "StatefulSet" })
	if err != nil {
		t.Fatal(err)
	}
	kept, err := readManifest(path)
	if err != nil || len(kept) != 1 || kept[0].Kind != "Namespace" {
		t.Fatalf("kept %+v, %v", kept, err)
	}
}
