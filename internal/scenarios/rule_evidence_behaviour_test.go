package scenarios

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/notification"
	"github.com/abahmed/kwatch/internal/replay"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// blamesRule reports whether a decision of the replay states the rule as
// its cause.
func blamesRule(result replay.Result, rule string) bool {
	for _, d := range result.Decisions {
		if c := d.Incident.Cause; c != nil && c.Rule == rule {
			return true
		}
	}
	return false
}

// A pod with dnsPolicy None whose name server is the cluster DNS
// Service asks the cluster DNS, and one that ran for half an hour with
// its own name server before a database link failed did not fail for
// it: no decision blames the pod's resolver and no message says it does
// not ask the cluster DNS (before: "its pods do not ask the cluster DNS
// (dnsPolicy or dnsConfig), so they cannot find a Service by name").
func TestResolverThatIsClusterDNSOrRanFineIsNotBlamed(t *testing.T) {
	for _, name := range []string{"own-dns-config-names-cluster-dns",
		"own-dns-config-database-fails-later"} {
		result := replayNamed(t, name)
		if blamesRule(result, explain.RuleOwnResolver) {
			t.Errorf("%s blames the pods' own resolver", name)
		}
		for _, m := range result.Messages {
			if text := notification.Text(m); strings.Contains(text,
				"do not ask the cluster DNS") {
				t.Errorf("%s says the pods do not ask it:\n%s", name, text)
			}
		}
	}
}

// Pods that fail from their start with a name server outside the
// cluster keep their resolver as the cause.
func TestOwnResolverFromStartIsStillBlamed(t *testing.T) {
	for _, name := range []string{
		"new-workload-asks-dns-outside-the-cluster",
		"new-workload-outside-dns-client-not-connected",
		"stuck-release-own-dns-config"} {
		if !blamesRule(replayNamed(t, name), explain.RuleOwnResolver) {
			t.Errorf("%s no longer blames the pods' own resolver", name)
		}
	}
}

// An expired Secret that pods mount is not why they crash on another
// certificate's TLS error twenty minutes later, and no message says that
// clients reject it while it is only seen in use (before: "Clients are
// rejecting it now" while every pod ran, then the crashes were told as
// the Secret "getting worse").
func TestExpiredSecretIsNotBlamedForAnotherTLSError(t *testing.T) {
	result := replayNamed(t,
		"certificate-expired-pods-fail-on-unknown-authority")
	if blamesRule(result, explain.RuleCertificateExpired) {
		t.Error("the expired Secret is blamed for the crashes")
	}
	for _, m := range result.Messages {
		if text := notification.Text(m); strings.Contains(text,
			"rejecting it") {
			t.Errorf("a message says clients reject it:\n%s", text)
		}
	}
}

// Pods that crash on a handshake their expired certificate fails keep
// it as their cause.
func TestExpiredCertificateHandshakeIsStillBlamed(t *testing.T) {
	for _, name := range []string{"certificate-expired",
		"wording-certificate-expired-handshake"} {
		result := replayNamed(t, name)
		if !blamesRule(result, explain.RuleCertificateExpired) {
			t.Errorf("%s no longer blames the expired certificate", name)
		}
	}
}
