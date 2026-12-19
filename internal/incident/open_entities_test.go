package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
)

func TestOpenEntitiesListsOpenIncidentsOnly(t *testing.T) {
	pod := inventory.CoreID("pod", "app", "web-1")
	container := inventory.CoreID("container", "app", "web-1/main")
	peer := inventory.CoreID("pod", "app", "web-2")
	workload := inventory.CoreID("deployment", "app", "web")
	impacted := inventory.CoreID("pod", "app", "web-3")
	merged := inventory.CoreID("pod", "app", "web-4")
	subject := inventory.CoreID("pod", "app", "web-5")
	done := inventory.CoreID("pod", "app", "done-1")
	m := NewManager(Config{}, nil)
	m.incidents["a"] = &Incident{ID: "a", Root: pod, Subject: subject,
		State: Open, Impact: []inventory.EntityID{impacted},
		Merged: []inventory.EntityID{merged},
		Members: map[detection.Key]detection.Finding{
			{Entity: container}: {Entity: container}},
		Belongs: Belongs{peer: workload}}
	m.incidents["b"] = &Incident{ID: "b", Root: done, State: Resolved}

	assert.ElementsMatch(t,
		[]inventory.EntityID{pod, container, peer, impacted, merged,
			subject},
		m.OpenEntities())
}
