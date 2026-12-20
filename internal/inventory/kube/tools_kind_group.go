package kube

import (
	"sync"

	"github.com/abahmed/kwatch/internal/inventory"
)

// toolKindGroups maps a kind a tool names to its API group, for a kind
// only one group has among the tools. A reference that names a kind and
// no group (an issuerRef, a secretStoreRef) is read with it: the group
// a user leaves out is the tool's own.
var toolKindGroups = sync.OnceValue(func() map[inventory.Kind]string {
	groups := map[inventory.Kind]string{}
	ambiguous := map[inventory.Kind]bool{}
	note := func(kind inventory.Kind, group string) {
		if old, ok := groups[kind]; ok && old != group {
			ambiguous[kind] = true
		}
		groups[kind] = group
	}
	for _, tool := range Tools {
		for _, p := range tool.Products {
			if !p.Anywhere {
				note(p.Kind, GroupFor(tool.Group))
			}
		}
		for _, use := range tool.Uses {
			for _, target := range use.Targets {
				note(target, GroupFor(use.GroupOf(tool)))
			}
		}
	}
	for kind := range ambiguous {
		delete(groups, kind)
	}
	return groups
})

// toolKindGroup is the API group of a kind the tools name, when only
// one of them does.
func toolKindGroup(kind inventory.Kind) (string, bool) {
	group, ok := toolKindGroups()[kind]
	return group, ok
}
