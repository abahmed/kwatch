package kube

import (
	"sort"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// States of a tool kwatch knows (Tools) in the cluster.
const (
	// ToolRead: the tool's API group is installed and kwatch watches
	// at least one of its kinds.
	ToolRead = "read"
	// ToolNotReadable: the tool is installed but none of its kinds is
	// watched, most often because kwatch's role cannot list them.
	ToolNotReadable = "not_readable"
)

// ToolState is a tool found in the cluster and whether kwatch reads it.
type ToolState struct {
	Name  string
	State string
}

// toolStates lists the known tools whose API group the cluster serves,
// by name: read when any of the group's types is watched, else not
// readable. A tool whose group is absent is not installed and is not
// listed.
func toolStates(
	watched, other []schema.GroupVersionResource,
) []ToolState {
	read, seen := map[string]bool{}, map[string]bool{}
	for _, gvr := range watched {
		for _, key := range typeKeys(gvr) {
			read[key], seen[key] = true, true
		}
	}
	for _, gvr := range other {
		for _, key := range typeKeys(gvr) {
			seen[key] = true
		}
	}
	var out []ToolState
	for _, tool := range Tools {
		key := tool.installedKey()
		if !seen[key] {
			continue
		}
		state := ToolNotReadable
		if read[key] {
			state = ToolRead
		}
		out = append(out, ToolState{Name: tool.Name, State: state})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// toolsLocked is toolStates of the watched and the other discovered
// types.
func (d *DynamicSource) toolsLocked() []ToolState {
	var watched, other []schema.GroupVersionResource
	for gvr := range d.running {
		watched = append(watched, gvr)
	}
	for gvr := range d.refused {
		other = append(other, gvr)
	}
	for gvr := range d.left {
		other = append(other, gvr)
	}
	return toolStates(watched, other)
}

// installedKey is what the cluster must serve for the tool to be
// installed: its API group, or one resource of it.
func (t Tool) installedKey() string {
	if t.Resource == "" {
		return t.Group
	}
	return t.Group + "/" + t.Resource
}

// typeKeys are the keys a served type is known by: its group and the
// resource of its group (see installedKey).
func typeKeys(gvr schema.GroupVersionResource) []string {
	return []string{gvr.Group, gvr.Group + "/" + gvr.Resource}
}
