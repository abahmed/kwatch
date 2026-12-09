package alertmanager

import "testing"

func TestLabelsDefaultsReadEachField(t *testing.T) {
	cases := []struct {
		label, field string
		get          func(Target) string
	}{
		{"namespace", "ns", func(t Target) string { return t.Namespace }},
		{"exported_namespace", "ns", func(t Target) string { return t.Namespace }},
		{"kubernetes_namespace", "ns", func(t Target) string { return t.Namespace }},
		{"pod", "p", func(t Target) string { return t.Pod }},
		{"pod_name", "p", func(t Target) string { return t.Pod }},
		{"exported_pod", "p", func(t Target) string { return t.Pod }},
		{"kubernetes_pod_name", "p", func(t Target) string { return t.Pod }},
		{"container", "c", func(t Target) string { return t.Container }},
		{"container_name", "c", func(t Target) string { return t.Container }},
		{"exported_container", "c", func(t Target) string { return t.Container }},
		{"deployment", "d", func(t Target) string { return t.Deployment }},
		{"statefulset", "s", func(t Target) string { return t.StatefulSet }},
		{"daemonset", "ds", func(t Target) string { return t.DaemonSet }},
		{"job_name", "j", func(t Target) string { return t.Job }},
		{"cronjob", "cj", func(t Target) string { return t.CronJob }},
		{"node", "n", func(t Target) string { return t.Node }},
		{"kubernetes_node", "n", func(t Target) string { return t.Node }},
		{"nodename", "n", func(t Target) string { return t.Node }},
		{"service", "sv", func(t Target) string { return t.Service }},
		{"exported_service", "sv", func(t Target) string { return t.Service }},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			got := NewLabels(nil).Extract(
				map[string]string{c.label: " " + c.field + " "}, nil)
			if c.get(got) != c.field {
				t.Fatalf("%s: got %+v", c.label, got)
			}
		})
	}
}

func TestLabelsJobAndInstanceAreNotRead(t *testing.T) {
	got := NewLabels(nil).Extract(map[string]string{
		"job": "kube-state-metrics", "instance": "10.0.0.5:9100"}, nil)
	if !got.Empty() {
		t.Fatalf("job and instance must select nothing: %+v", got)
	}
}

func TestLabelsOverrideReplacesOnlyThatField(t *testing.T) {
	l := NewLabels(map[string][]string{"namespace": {"k8s_ns"},
		"deployment": {}})
	got := l.Extract(map[string]string{"namespace": "old", "k8s_ns": "new",
		"deployment": "api", "pod": "p"}, nil)
	if got.Namespace != "new" || got.Deployment != "" || got.Pod != "p" {
		t.Fatalf("override: %+v", got)
	}
}

func TestLabelsCommonOnlyFillsWhatAlertLacks(t *testing.T) {
	got := NewLabels(nil).Extract(
		map[string]string{"namespace": "a"},
		map[string]string{"namespace": "b", "pod": "p"})
	if got.Namespace != "a" || got.Pod != "p" {
		t.Fatalf("common labels: %+v", got)
	}
}
