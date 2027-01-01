package explain

import (
	"testing"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// A rate of network card or runtime errors, or a garbage collection
// that freed too little, explains a pod's crash, probe or pull only when
// the pod's own error is of the node's kind. What only the node's
// machinery does needs no words.
func TestWeakNodeModesNeedTheNodesWords(t *testing.T) {
	for _, tt := range []struct {
		node, effect detection.Mode
		text         string
		want         bool
	}{
		{detection.ModeNetworkErrors, detection.ModeCrashLoop, "", false},
		{detection.ModeNetworkErrors, detection.ModeCrashLoop,
			"Error: invalid value for --mode: \"fast\"", false},
		{detection.ModeNetworkErrors, detection.ModeCrashLoop,
			"dial tcp 10.0.0.5:5432: i/o timeout", true},
		{detection.ModeNetworkErrors, detection.ModeCreating, "", true},
		{detection.ModeRuntimeErrors, detection.ModeCrashLoop, "", false},
		{detection.ModeRuntimeErrors, detection.ModeProbe, "Liveness " +
			"probe errored: rpc error: code = DeadlineExceeded desc = " +
			"failed to exec in container: timeout 1s exceeded", true},
		{detection.ModeRuntimeErrors, detection.ModeCreateError, "", true},
		{detection.ModeDiskImageGCFailed, detection.ModeImagePull,
			"failed to authorize: 401 Unauthorized", false},
		{detection.ModeDiskImageGCFailed, detection.ModeImagePull,
			"registry.example/app:2: not found", false},
		{detection.ModeDiskImageGCFailed, detection.ModeImagePull,
			"write /var/lib/containerd/ingest/data: no space left on " +
				"device", true},
		{detection.ModeDiskPressure, detection.ModeEvicted, "", true},
	} {
		f := newFixture(t)
		effect := nodeTextCase(f, tt.node, tt.effect, tt.text)
		c, ok := f.explain().CauseOf(effect)
		if got := ok && c.Root.String() == "node//n1"; got != tt.want {
			t.Errorf("%s node, %s pod %q: node blamed %v, want %v",
				tt.node, tt.effect, tt.text, got, tt.want)
		}
	}
}

// nodeTextCase is nodeCase with the effects' error text.
func nodeTextCase(
	f *fixture, nodeMode, effectMode detection.Mode, text string,
) inventory.EntityID {
	nodes := f.nodes("zone-a", "n1", "n2")
	f.fail(nodes[0], nodeMode, failingH, 1, "")
	a := f.workload("shop", "api", 2, nodes...)
	b := f.workload("shop", "service-a", 2, nodes...)
	f.fail(a[0], effectMode, failingH, 2, text)
	f.fail(b[0], effectMode, failingH, 2, text)
	return a[0]
}

// A pod that started after its last error naming a full address range
// got its address: the range no longer explains it, whatever is still
// left of the error. Its twin, never started, is the node's.
func TestNodeNoPodAddressEndsOnceThePodStarts(t *testing.T) {
	for _, started := range []bool{false, true} {
		f := newFixture(t)
		effect := sandboxFails(f, "")
		f.note(effect, "Failed to create pod sandbox: failed to setup "+
			"network for sandbox: failed to allocate for range 0: no IP "+
			"addresses available in range set: 10.244.1.1-10.244.1.254")
		if started {
			f.attrs(effect, map[string]inventory.Value{
				kube.AttrContainersStarted: inventory.Time(
					t0.Add(3 * time.Minute))})
		}
		c, ok := f.explain().CauseOf(effect)
		blamed := ok && c.Row == RuleNodeNoPodAddress
		if blamed == started {
			t.Errorf("started %v: blamed by %q = %v", started, c.Row,
				blamed)
		}
	}
}

// The cluster DNS is named only by a resolver's own words; a program's
// own "lookup" that timed out on a call is not one. A webhook is named
// only by the API server's words, never by a name that holds the word.
func TestSignalsReadOnlyTheirOwnWords(t *testing.T) {
	for _, tt := range []struct {
		signal Signal
		text   string
		want   bool
	}{
		{SignalDNS, "dial tcp: lookup db.shop.svc.cluster.local on " +
			"10.96.0.10:53: read udp 10.244.1.5:43210->10.96.0.10:53: " +
			"i/o timeout", true},
		{SignalDNS, "lookup db on [fd00::a]:53: dial udp " +
			"[fd00::a]:53: i/o timeout", true},
		{SignalDNS, "Get \"https://api.example\": dial tcp: lookup " +
			"api.example: i/o timeout", true},
		{SignalDNS, "java.net.UnknownHostException: db: Temporary " +
			"failure in name resolution", true},
		{SignalDNS, "getaddrinfo EAI_AGAIN db", true},
		{SignalDNS, "No such host is known. (db:5432)", true},
		{SignalDNS, "session lookup failed: read tcp 10.244.1.5:51234->" +
			"10.100.12.7:6379: i/o timeout", false},
		{SignalDNS, "user lookup in ldap failed: LDAP Result Code 200 " +
			"\"Network Error\": i/o timeout", false},
		{SignalDNS, "lookup of user 42 took too long; dial tcp " +
			"10.0.0.5:5432: i/o timeout", false},
		{SignalWebhook, "Internal error occurred: failed calling " +
			"webhook \"validate.example.com\": failed to call webhook: " +
			"Post \"https://hook.svc:443/validate\": context deadline " +
			"exceeded", true},
		{SignalWebhook, "admission webhook \"deny.example.com\" denied " +
			"the request: image not allowed", true},
		{SignalWebhook, "Error creating: pods \"event-webhook-5d-x\" is " +
			"forbidden: exceeded quota: compute, requested: cpu=1", false},
		{SignalWebhook, "pull registry.example/webhook-server:1", false},
	} {
		if got := hasSignal(tt.signal, tt.text); got != tt.want {
			t.Errorf("%s in %q = %v, want %v", tt.signal, tt.text, got,
				tt.want)
		}
	}
}

// A create the API server refused for a named quota, and that names no
// webhook, was not refused by a webhook, even one that fails closed.
func TestNamedQuotaRulesOutAWebhook(t *testing.T) {
	f := newFixture(t)
	hook := inventory.CoreID(kube.KindValidatingHook, "", "policy")
	f.attrs(hook, map[string]inventory.Value{
		kube.AttrWebhookNames:  inventory.Text("validate.example.com"),
		kube.AttrFailurePolicy: inventory.Text("Fail")})
	v := newView(f.snapshot())
	quota := "error creating: pods \"event-webhook-5d-x\" is forbidden: " +
		"exceeded quota: compute, requested: requests.cpu=1"
	if !v.otherWebhook(hook, quota) {
		t.Error("a quota's refusal is read as the webhook's")
	}
	if v.otherWebhook(hook, "error creating: internal error occurred") {
		t.Error("a webhook that fails closed is ruled out by nothing")
	}
}
