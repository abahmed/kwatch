package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

func TestOpenEntitiesListsTheCauseOfAnOpenIncident(t *testing.T) {
	pod := inventory.CoreID("pod", "app", "web-1")
	cause := inventory.EntityID{Group: "ops.example.io", Kind: "request",
		Namespace: "app", Name: "r-1"}
	blamed := inventory.EntityID{Group: "ops.example.io", Kind: "claim",
		Namespace: "app", Name: "c-1"}
	m := NewManager(Config{}, nil)
	m.incidents["a"] = &Incident{ID: "a", Root: pod, State: Open,
		Cause: &rootcause.CauseRecord{Root: cause,
			Change: &inventory.Change{Entity: blamed, Deleted: true}}}

	assert.ElementsMatch(t, []inventory.EntityID{pod, cause, blamed},
		m.OpenEntities())
}
