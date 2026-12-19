package explain

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A dependency kwatch's probe reaches is not blamed for the callers'
// failures: it answers. Two things the probe can still see from kwatch's
// own pod put that in doubt, and each is blamed only together with the
// callers' own words:
//
//   - it connects, but slowly (past the slow limit), and its callers
//     fail with a timeout;
//   - it connects, but kwatch cannot complete or trust its TLS
//     handshake, and its callers fail with a TLS error.
//
// Both are read from kwatch's pod. The app's pod may take another path
// (a NetworkPolicy, a proxy, another node) or hold another trust store,
// so the causes are worded "from kwatch", need the callers' own words
// and the failures of several workloads (EndpointMinWorkloads). A defect
// of the peer's own certificate (expired, wrong name) or a failed connect
// fails the probe itself and is the unreachable row's.
const (
	// ModeEndpointSlow is an endpoint that connects slowly from kwatch.
	ModeEndpointSlow detection.Mode = "EndpointSlow"
	// ModeEndpointTLS is an endpoint whose TLS handshake kwatch cannot
	// complete; the finer mode is the handshake's state.
	ModeEndpointTLS detection.Mode = "EndpointTLS"
)

func init() {
	registerEvidence(evidenceSource{name: "probes",
		kind: KindExternalEndpoint, link: LinkCalls,
		modes: func(v *view, id, effect inventory.EntityID) []modeHealth {
			return v.probeDegradedModes(id, effect)
		}})
}

var probeDegradedRows = []Row{
	{
		Name: RuleExternalEndpointSlow,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{ModeEndpointSlow}},
		Link:   LinkCalls,
		Effect: Side{Kind: kube.KindPod, Modes: signatureFailures},
		// One workload that fails on a dependency that merely looks
		// slow from kwatch is that workload's problem until others
		// fail on it too.
		Prior: 0.6, MinWorkloads: EndpointMinWorkloads,
	},
	{
		Name: RuleExternalEndpointTLS,
		Cause: Side{Kind: KindExternalEndpoint,
			Modes: []detection.Mode{ModeEndpointTLS}},
		Link:   LinkCalls,
		Effect: Side{Kind: kube.KindPod, Modes: signatureFailures},
		// One workload that fails on a dependency that merely looks
		// slow from kwatch is that workload's problem until others
		// fail on it too.
		Prior: 0.6, MinWorkloads: EndpointMinWorkloads,
	},
}

// probeDegradedModes are the pseudo modes of an endpoint kwatch's probe
// reaches, read from the effect: its words say how its call failed, and
// the probe says what is odd about the endpoint. Nothing is blamed when
// the effect's workload fails on one node only: that node's path is the
// difference (failsOnOneNodeOnly).
func (v *view) probeDegradedModes(
	id, effect inventory.EntityID,
) []modeHealth {
	class, ok := v.calledClass(effect, id.Name)
	if !ok || v.failsOnOneNodeOnly(effect) {
		return nil
	}
	e, ok := v.s.Model.Entity(id)
	if !ok || !probeConnects(e) {
		return nil
	}
	switch {
	case class == endpointUnreachable && probeSlow(e):
		return pseudoFailing(ModeEndpointSlow)
	case class == endpointTLS:
		if state := attrText(e, kube.AttrTLSState); state ==
			kube.TLSUntrusted || state == kube.TLSHandshake {
			return pseudoFailing(ModeEndpointTLS + "." + detection.Mode(
				strings.ToUpper(state[:1])+state[1:]))
		}
	}
	return nil
}

// probeConnects reports an endpoint whose probe connected.
func probeConnects(e inventory.Entity) bool {
	healthy, known := e.Attribute(kube.AttrHealthy)
	if !known {
		return false
	}
	ok, _ := healthy.Value.AsBool()
	return ok
}

// probeSlow reports an endpoint whose probe took longer to connect
// than the slow limit it was recorded with.
func probeSlow(e inventory.Entity) bool {
	limit, ok := attrNumber(e, kube.AttrLatencySlowMS)
	if !ok || limit <= 0 {
		return false
	}
	took, ok := attrNumber(e, kube.AttrLatencyMS)
	return ok && took >= limit
}
