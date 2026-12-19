package kube

import (
	"sort"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

// MaxDynamicStatusKinds caps DynamicStatus.Kinds, so a cluster with
// thousands of custom resource types cannot grow the health response.
const MaxDynamicStatusKinds = 50

// DynamicStatus summarises the dynamic watch plan.
type DynamicStatus struct {
	// Watched counts running watches by mode; Synced those whose cache
	// holds the whole list.
	Watched map[WatchMode]int
	Synced  int
	// Skipped counts discovered types left out by the budget.
	Skipped int
	// Unavailable counts types that could not be watched: refused by
	// the API, or metadata types without a metadata client.
	Unavailable int
	// Capped counts watched types with objects left out by an object
	// cap; they are also counted in Watched.
	Capped int
	// Reasons counts skipped, unavailable and capped types by reason.
	Reasons map[string]int
	// OptionalDenied counts the types the API refused that kwatch's
	// role does not need (optionalKind), such as custom resources.
	OptionalDenied int
	// Kinds lists at most MaxDynamicStatusKinds of those types, the
	// ones kwatch's checks need first, then sorted by name;
	// KindsTruncated is set when more were left out.
	Kinds          []DynamicKind
	KindsTruncated bool
	// Ran is set once a discovery has finished; before that, or when
	// dynamic discovery is off, there is no partial discovery to report.
	Ran bool
	// Complete is false when the last discovery was partial; it only
	// means something when Ran is set.
	Complete bool
	// Tools are the known tools the cluster has (toolStates).
	Tools []ToolState
}

// DynamicKind is one dynamic resource type that is skipped, unavailable
// or capped, named "resource.group" (or "resource" for the core group).
// Optional marks a type the API refused that kwatch's checks do not
// need (optionalKind), such as a custom resource.
type DynamicKind struct {
	Resource string
	Reason   string
	Optional bool
}

// dynamicKind is the DynamicKind of a noted type.
func dynamicKind(resource, reason string) DynamicKind {
	return DynamicKind{Resource: resource, Reason: reason,
		Optional: reason == ReasonPermissionDenied &&
			optionalKind(resource)}
}

func resourceName(gvr schema.GroupVersionResource) string {
	if gvr.Group == "" {
		return gvr.Resource
	}
	return gvr.Resource + "." + gvr.Group
}

// boundDynamicKinds sorts kinds, the needed ones before the optional
// ones and then by name, and keeps the first MaxDynamicStatusKinds,
// reporting whether any were dropped. A needed type is never left out
// for an optional one.
func boundDynamicKinds(kinds []DynamicKind) ([]DynamicKind, bool) {
	sort.Slice(kinds, func(i, j int) bool {
		if kinds[i].Optional != kinds[j].Optional {
			return !kinds[i].Optional
		}
		if kinds[i].Resource != kinds[j].Resource {
			return kinds[i].Resource < kinds[j].Resource
		}
		return kinds[i].Reason < kinds[j].Reason
	})
	if len(kinds) > MaxDynamicStatusKinds {
		return kinds[:MaxDynamicStatusKinds], true
	}
	return kinds, false
}

// optionalDenied counts the kinds refused to kwatch that its role does
// not need; kinds holds every noted type, before the bound.
func optionalDenied(kinds []DynamicKind) int {
	n := 0
	for _, k := range kinds {
		if k.Optional {
			n++
		}
	}
	return n
}
