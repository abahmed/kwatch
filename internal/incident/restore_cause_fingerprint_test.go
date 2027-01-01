package incident

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// selfBlamed is an incident whose cause blames its own root through a
// root finding that is not a member (yet).
func selfBlamed() (*Incident, detection.Finding) {
	root := inventory.EntityID{Kind: kube.KindDeployment,
		Namespace: "shop", Name: "api"}
	f := sig(root, reasons.WorkloadNeverReady, detection.Warning)
	p := &Incident{Root: root, Members: map[detection.Key]detection.Finding{},
		Cause: &rootcause.CauseRecord{Rule: "self", Root: root,
			RootFindings: []detection.Finding{f}}}
	return p, f
}

// A root finding of the cause that the restored record was saved with
// is not an extra finding of the cause while it has not rejoined: its
// detector may raise it again minutes after the restart, and the cause
// identity that fingerprints the incident must not change then.
func TestSavedRootFindingIsNotAnExtraOfTheCause(t *testing.T) {
	p, f := selfBlamed()
	assert.Equal(t, f.Entity.String()+"="+f.Reason, causeOwnIdentity(p),
		"an unknown root finding names the cause")

	p.restored, p.formerKeys = true, []detection.Key{f.Key()}
	assert.Empty(t, causeOwnIdentity(p), "a saved one does not")

	p.formerKeys = nil
	p.Members[f.Key()] = f
	assert.Empty(t, causeOwnIdentity(p), "a member never does")
}

// A chain cause names every reason seen of it in this incident, and the
// reasons seen are not saved: after a restart one that aged out of the
// cause is missing. An identity that names only reasons the told one
// names is the told one, so no "material change" goes out for it; a
// reason never told is news as before.
func TestRestoredChainCauseKeepsTheReasonsTold(t *testing.T) {
	root := inventory.EntityID{Kind: kube.KindDeployment,
		Namespace: "shop", Name: "api"}
	helper := inventory.EntityID{Kind: kube.KindContainer,
		Namespace: "shop", Name: "api-a/fetch"}
	p := &Incident{Root: root, Members: map[detection.Key]detection.Finding{},
		causeChain: true, restored: true,
		Cause: &rootcause.CauseRecord{Rule: "helper-container-blocks-pod",
			Root: helper, RootFindings: []detection.Finding{
				sig(helper, reasons.CrashLoopBackOff, detection.Critical)}}}
	told := chainPrefix + reasons.CrashLoopBackOff + "," +
		reasons.InitContainerError
	p.causes.record(told)
	assert.Equal(t, told, causeOwnIdentity(p), "a reason told aged out")

	p.Cause.RootFindings = append(p.Cause.RootFindings,
		sig(helper, reasons.OOMKilled, detection.Critical))
	assert.Equal(t, chainPrefix+reasons.CrashLoopBackOff+","+
		reasons.OOMKilled, causeOwnIdentity(p), "a reason never told")
}
