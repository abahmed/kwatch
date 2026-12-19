package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// makerIncident is the incident of a tool object that fails on its own,
// with a cause whose chain runs through chain to its last entry, and
// with end as a member when joined is set.
func makerIncident(
	joined, symptom bool, chain ...inventory.EntityID,
) *Incident {
	maker := entity("certificate", "tls-1")
	p := incidentOf(maker, nil,
		sig(maker, "CustomResourceFailure", detection.Warning))
	end := chain[len(chain)-1]
	if joined {
		s := sig(end, "Joined", detection.Warning)
		s.Symptom = symptom
		p.Members[s.Key()] = s
	}
	p.Cause = &rootcause.CauseRecord{Rule: "producer-failing", Root: maker,
		Chain: append([]inventory.EntityID{maker}, chain...)}
	return p
}

// An object the cause reaches through a dependency is news once it
// joins: an Ingress waiting for the Secret the root makes.
func TestAffectedObjectJoiningIsNews(t *testing.T) {
	secret := entity(kube.KindSecret, "tls")
	ingress := entity(kube.KindIngress, "shop")
	before := fingerprint(makerIncident(false, false, secret, ingress))
	after := makerIncident(true, false, secret, ingress)
	assert.NotEqual(t, before, fingerprint(after))
	assert.Equal(t, ingress.String(), affectedObject(after))
}

// A direct dependent, a joining symptom, a pod or a workload is not an
// affected object of its own: the impact size and the root's own message
// already speak for them.
func TestAffectedObjectLeavesOtherMembersOut(t *testing.T) {
	secret := entity(kube.KindSecret, "tls")
	cases := map[string]*Incident{
		"direct dependent": makerIncident(true, false,
			entity(kube.KindIngress, "shop")),
		"symptom": makerIncident(true, true, secret,
			entity(kube.KindIngress, "shop")),
		"pod": makerIncident(true, false, secret,
			entity(kube.KindPod, "api-1")),
		"workload": makerIncident(true, false, secret,
			entity(kube.KindDeployment, "api")),
		"not a member": makerIncident(false, false, secret,
			entity(kube.KindIngress, "shop")),
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Empty(t, affectedObject(p))
		})
	}
	root := makerIncident(true, false, secret, entity("certificate",
		"tls-1"))
	assert.Empty(t, affectedObject(root), "the root itself")
	ingress := entity(kube.KindIngress, "shop")
	advised := makerIncident(false, false, secret, ingress)
	risk := sig(ingress, "Risk.NoTLS", detection.Warning)
	risk.Advisory = true
	advised.Members[risk.Key()] = risk
	assert.Empty(t, affectedObject(advised), "a risk")
}
