package pipeline

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/incident"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/scope"
)

// reasonScope keeps out the findings of the reasons it names, as a
// silence does, and calls their hold a silence.
type reasonScope map[string]bool

func (s reasonScope) Allows(_ inventory.Reader, f detection.Finding) bool {
	return !s[f.Reason]
}

func (s reasonScope) Hold(_ inventory.Reader, f detection.Finding) string {
	if s[f.Reason] {
		return scope.HoldSilenced
	}
	return ""
}

// advisoryIncident is a crash loop with a configuration risk of its
// Deployment riding along as an advisory member.
func advisoryIncident() incident.Incident {
	crash := detection.Finding{Entity: inventory.EntityID{Kind: "container",
		Namespace: "shop", Name: "api-1/app"}, Reason: "CrashLoopBackOff"}
	risk := detection.Finding{Entity: inventory.EntityID{
		Kind: "deployment", Namespace: "shop", Name: "api"},
		Reason: "Risk.NoReadinessProbe", Advisory: true}
	return incident.Incident{Members: map[detection.Key]detection.Finding{
		crash.Key(): crash, risk.Key(): risk}}
}

// A silence of every failing reason holds the incident back: the
// configuration risk riding along is not a failure people silence.
func TestScopeAndHoldIgnoreAdvisoryMembersOfAFailure(t *testing.T) {
	silenced := reasonScope{"CrashLoopBackOff": true}
	p := advisoryIncident()

	assert.False(t, IncidentScope(nil, silenced)(p))
	why, held := IncidentHold(nil, silenced)(p)
	assert.True(t, held)
	assert.Equal(t, incident.HeldSilenced, why)

	open := reasonScope{}
	assert.True(t, IncidentScope(nil, open)(p))
	_, held = IncidentHold(nil, open)(p)
	assert.False(t, held)
}

// An incident of configuration risks alone is judged by them.
func TestScopeJudgesAnIncidentOfRisksAlone(t *testing.T) {
	p := advisoryIncident()
	for k, f := range p.Members {
		if !f.Advisory {
			delete(p.Members, k)
		}
	}

	assert.True(t, IncidentScope(nil, reasonScope{})(p))
	risks := reasonScope{"Risk.NoReadinessProbe": true}
	assert.False(t, IncidentScope(nil, risks)(p))
	_, held := IncidentHold(nil, risks)(p)
	assert.True(t, held)
}
