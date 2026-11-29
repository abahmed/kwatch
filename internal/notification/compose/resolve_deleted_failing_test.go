package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// An object deleted before it got well is said to be deleted, never
// healthy or recovered; a Job also never completed.
func TestResolveSaysDeletedWhileFailing(t *testing.T) {
	job := inventory.CoreID(kube.KindJob, "default", "migrate")
	tests := []struct {
		name string
		gone func(incident.Incident) inventory.EntityID
		want string
	}{
		{"own object", func(p incident.Incident) inventory.EntityID {
			return p.Root
		}, "Pod api-1 in default was deleted while failing."},
		{"a Job", func(incident.Incident) inventory.EntityID {
			return job
		}, "Job migrate in default was deleted after it failed; " +
			"it never completed."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := resolvedAfterHold(podCrash(incident.Notify))
			p.DeletedFailing = tt.gone(p)

			_, got := resolveNote(caseFacts{p: p, now: writerNow})

			if lead := got[0].text; lead != tt.want {
				t.Fatalf("lead %q, want %q", lead, tt.want)
			}
			for _, s := range got {
				if strings.Contains(s.text, "healthy") ||
					strings.Contains(s.text, "recovered") {
					t.Fatalf("claims a recovery: %q", s.text)
				}
			}
		})
	}
}

// A node keeps its own wording even when it is the deleted object.
func TestResolveDeletedWhileFailingKeepsNodeWording(t *testing.T) {
	p := resolvedAfterHold(podCrash(incident.Notify))
	p.Root = inventory.CoreID(kube.KindNode, "", "n1")
	p.Members = nil
	p.DeletedFailing = p.Root

	_, got := resolveNote(caseFacts{p: p, now: writerNow})

	if strings.Contains(got[0].text, "while failing") {
		t.Fatalf("a node has its own wording, got %q", got[0].text)
	}
}
