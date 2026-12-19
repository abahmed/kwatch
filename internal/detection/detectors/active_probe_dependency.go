package detectors

import "github.com/abahmed/kwatch/internal/inventory/kube"

// dependencyFailureWords say how the probe of a dependency failed when
// the failure is a missing route or a certificate defect of the peer.
// Each says it is what kwatch's own pod saw: the app's pod may reach the
// peer by another path. A certificate defect fails the probe whatever
// trust store reads it: the certificate is expired or for another name.
func dependencyFailureWords(kind string) (string, bool) {
	switch kind {
	case kube.FailureNoRoute:
		return "has no route from kwatch's pod", true
	case kube.FailureTLSExpired:
		return "presents a certificate that is expired or not yet valid " +
			"(seen from kwatch)", true
	case kube.FailureTLSHostname:
		return "presents a certificate for another host name (seen " +
			"from kwatch)", true
	}
	return "", false
}
