package alertmanager

import "strings"

// The fields kwatch reads from an alert's labels. Order is the order
// the resolver tries workload kinds in.
const (
	FieldNamespace   = "namespace"
	FieldPod         = "pod"
	FieldContainer   = "container"
	FieldDeployment  = "deployment"
	FieldStatefulSet = "statefulset"
	FieldDaemonSet   = "daemonset"
	FieldJob         = "job"
	FieldCronJob     = "cronjob"
	FieldNode        = "node"
	FieldService     = "service"
)

// Fields lists every field, for validation and docs.
var Fields = []string{
	FieldNamespace, FieldPod, FieldContainer, FieldDeployment,
	FieldStatefulSet, FieldDaemonSet, FieldJob, FieldCronJob,
	FieldNode, FieldService,
}

// defaultLabels are the label names read for each field, first non-empty
// wins. They follow the kube-state-metrics, kube-prometheus and cAdvisor
// conventions. "job" is not here: in Prometheus it is the scrape job.
// "instance" is never parsed: ip:port is not a name.
var defaultLabels = map[string][]string{
	FieldNamespace: {"namespace", "exported_namespace",
		"kubernetes_namespace"},
	FieldPod: {"pod", "pod_name", "exported_pod",
		"kubernetes_pod_name"},
	FieldContainer:   {"container", "container_name", "exported_container"},
	FieldDeployment:  {"deployment"},
	FieldStatefulSet: {"statefulset"},
	FieldDaemonSet:   {"daemonset"},
	FieldJob:         {"job_name"},
	FieldCronJob:     {"cronjob"},
	FieldNode:        {"node", "kubernetes_node", "nodename"},
	FieldService:     {"service", "exported_service"},
}

// Labels says which label names feed each field.
type Labels struct {
	names map[string][]string
}

// NewLabels returns the defaults with overrides applied. An override
// replaces that field's defaults; an empty list turns the field off.
// Keys that are not fields are ignored (config check warns about them).
func NewLabels(overrides map[string][]string) Labels {
	names := make(map[string][]string, len(defaultLabels))
	for field, list := range defaultLabels {
		names[field] = list
	}
	for field, list := range overrides {
		if _, ok := defaultLabels[field]; ok {
			names[field] = list
		}
	}
	return Labels{names: names}
}

// Target is what an alert's labels name, before any lookup.
type Target struct {
	Namespace, Pod, Container          string
	Deployment, StatefulSet, DaemonSet string
	Job, CronJob, Node, Service        string
}

// Empty reports that no field is set.
func (t Target) Empty() bool { return t == Target{} }

// Extract reads the fields from the alert's labels; for a field the
// alert lacks, common labels are the fallback.
func (l Labels) Extract(alert, common map[string]string) Target {
	read := func(field string) string {
		for _, set := range []map[string]string{alert, common} {
			for _, name := range l.names[field] {
				if v := strings.TrimSpace(set[name]); v != "" {
					return v
				}
			}
		}
		return ""
	}
	return Target{
		Namespace: read(FieldNamespace), Pod: read(FieldPod),
		Container:   read(FieldContainer),
		Deployment:  read(FieldDeployment),
		StatefulSet: read(FieldStatefulSet),
		DaemonSet:   read(FieldDaemonSet), Job: read(FieldJob),
		CronJob: read(FieldCronJob), Node: read(FieldNode),
		Service: read(FieldService),
	}
}
