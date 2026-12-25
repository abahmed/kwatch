package explain

import (
	"slices"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// upstreamFamilies are the rows of the hidden-upstream table and, for
// each, the kinds whose loss must hold its verdict back. The list is
// the test's own: a row or a kind dropped from the table fails here.
var upstreamFamilies = []struct {
	row  string
	want string
	hide []inventory.Kind
}{
	{"metrics-api-down", "apiservice//v1beta1.metrics.k8s.io",
		calledKinds},
	{"apiservice-unavailable", "apiservice//v1.x.example",
		calledKinds},
	{RuleWebhookRejects, "validatingwebhookconfiguration//policy",
		calledKinds},
	{"webhook-backend-missing", "service/kyverno/kyverno-svc",
		[]inventory.Kind{kube.KindHelmRelease}},
	{"service-no-endpoints", "service/policy/hook",
		[]inventory.Kind{kube.KindHPA}},
	{RowDNSServing, "deployment/kube-system/coredns",
		[]inventory.Kind{kube.KindService}},
	{"cluster-dns-failing", "cluster-dns//cluster-dns",
		[]inventory.Kind{kube.KindService, kube.KindClusterRole,
			kube.KindClusterRoleBinding}},
	{RuleLivenessKillsBeforeReady, "deployment/shop/api",
		[]inventory.Kind{kube.KindService}},
	{RuleOwnChange, "httproute.gateway.networking.k8s.io/shop/service-a",
		[]inventory.Kind{kube.KindService}},
	{"claim-not-usable", "persistentvolumeclaim/data/vol",
		[]inventory.Kind{kube.KindStorageClass, kube.KindEvent}},
	{"node-agent-failing", "pod/kube-system/cni-n1",
		[]inventory.Kind{kube.KindEvent}},
	{"shared-node", "node//n1", []inventory.Kind{kube.KindEvent}},
	{RuleConfigMissingOrChanged, "secret/shop/db-creds",
		[]inventory.Kind{"certificate", "externalsecret"}},
	{RuleProducerFailing,
		"externalsecret.external-secrets.io/shop/db-creds",
		[]inventory.Kind{"secretstore", "clustersecretstore"}},
}

// familyCase finds the fixture of a row that blames want.
func familyCase(t *testing.T, row, want string) rowCase {
	t.Helper()
	groups := [][]rowCase{clusterRowCases, genericRowCases,
		workloadRowCases, dnsServingRowCases, livenessRowCases,
		agentRowCases, sharedRowCases, toolRowCases}
	for _, group := range groups {
		for _, tc := range group {
			if tc.row == row && tc.want == want {
				return tc
			}
		}
	}
	t.Fatalf("no fixture for row %s blaming %s", row, want)
	return rowCase{}
}

// requireHeld fails unless effect has no cause but its own workload,
// and the areas name what could not be seen.
func requireHeld(
	t *testing.T, e Explanation, effect inventory.EntityID, want string,
) {
	t.Helper()
	if c, ok := e.CauseOf(effect); ok && c.Row != selfRow.Name {
		t.Fatalf("%s blamed on %s (%s) with %s unreadable", effect,
			c.Root, c.Row, want)
	}
	for _, area := range e.Areas {
		if slices.Contains(area.Unverified, want) {
			return
		}
	}
	t.Fatalf("areas = %+v, want %q noted", e.Areas, want)
}

// A row whose blamed object depends on a kind kwatch cannot read states
// no cause: the cause is unknown and the unreadable kind is named. With
// the kind readable, the row names its root as before.
func TestHiddenUpstreamHoldsBackTheRow(t *testing.T) {
	for _, family := range upstreamFamilies {
		tc := familyCase(t, family.row, family.want)
		for _, kind := range family.hide {
			t.Run(family.row+"/"+string(kind), func(t *testing.T) {
				f := newFixture(t)
				effect := tc.build(f)
				requireCause(t, f.explain(), effect, family.want)
				f = newFixture(t)
				effect = tc.build(f)
				e := Explain(hide(f.snapshot(), kind))
				requireHeld(t, e, effect, rootcause.UnverifiedScope(
					inventory.EntityID{Kind: kind}))
			})
		}
	}
}

// A kind the row does not depend on does not hold it back.
func TestHiddenKindOutsideTheRowLeavesItStated(t *testing.T) {
	tc := familyCase(t, "metrics-api-down",
		"apiservice//v1beta1.metrics.k8s.io")
	f := newFixture(t)
	effect := tc.build(f)
	e := Explain(hide(f.snapshot(), kube.KindSecret))
	requireCause(t, e, effect, "apiservice//v1beta1.metrics.k8s.io")
}

func TestHiddenUpstreamOfAnyOtherRowIsEmpty(t *testing.T) {
	f := newFixture(t)
	v := newView(hide(f.snapshot(), calledKinds...))
	got := v.hiddenUpstreamOf("quota-exhausted",
		inventory.CoreID(kube.KindQuota, "shop", "q"),
		inventory.CoreID(kube.KindPod, "shop", "p"), false)
	if len(got) != 0 {
		t.Fatalf("hiddenUpstreamOf = %v, want none", got)
	}
}

// The entries that hold only for a kind of blamed object, an error or
// a blamed object that says so.
func TestHiddenUpstreamEntriesAreGated(t *testing.T) {
	route := inventory.NewEntityID("gateway.networking.k8s.io",
		"httproute", "shop", "r")
	configmap := inventory.CoreID(kube.KindConfigMap, "shop", "c")
	volume := inventory.CoreID(KindScheduling, "",
		"0/3 nodes are available: persistentvolumeclaim not bound")
	memory := inventory.CoreID(KindScheduling, "", "Insufficient memory")
	pod := inventory.CoreID(kube.KindPod, "shop", "p")
	f := newFixture(t)
	f.fail(pod, detection.ModeCrashLoop, failingH, 1,
		"dial tcp 10.0.0.4:5432: connect: connection refused")
	hidden := []inventory.Kind{kube.KindService, kube.KindNetworkPolicy,
		kube.KindPVC, kube.KindPV}
	v := newView(hide(f.snapshot(), hidden...))
	cases := []struct {
		name        string
		row         string
		cause       inventory.EntityID
		effect      inventory.EntityID
		want        []string
		wantNothing bool
	}{
		{name: "route edit", row: RuleOwnChange, cause: route,
			effect: pod, want: []string{"services"}},
		{name: "workload edit", row: RuleOwnChange,
			cause:  inventory.CoreID(kube.KindDeployment, "shop", "d"),
			effect: pod, wantNothing: true},
		{name: "scheduler names volumes", row: "scheduler-capacity",
			cause: volume, effect: pod,
			want: []string{"persistent volumes", "volume claims"}},
		{name: "scheduler names memory", row: "scheduler-capacity",
			cause: memory, effect: pod, wantNothing: true},
		{name: "config edit and a refused connection",
			row: RuleConfigMapMissingOrChanged, cause: configmap,
			effect: pod, want: []string{"network policies"}},
	}
	for _, tc := range cases {
		got := v.hiddenUpstreamOf(tc.row, tc.cause, tc.effect, false)
		if tc.wantNothing && len(got) != 0 ||
			!tc.wantNothing && !slices.Equal(got, tc.want) {
			t.Errorf("%s: hiddenUpstreamOf = %v, want %v", tc.name,
				got, tc.want)
		}
	}
	for name, want := range map[string][]string{
		"dial tcp pg.data.svc.cluster.local:5432: refused": {"services"},
		"panic: license check failed for tenant #":         nil,
	} {
		got := v.hiddenUpstreamOf("shared-failure-signature",
			inventory.CoreID(KindFailureSignature, "", name), pod, false)
		if !slices.Equal(got, want) {
			t.Errorf("signature %q: hiddenUpstreamOf = %v, want %v",
				name, got, want)
		}
	}
	other := newFixture(t)
	other.fail(pod, detection.ModeCrashLoop, failingH, 1,
		"open /etc/app.conf: no such file")
	v = newView(hide(other.snapshot(), kube.KindNetworkPolicy))
	if got := v.hiddenUpstreamOf(RuleConfigMapMissingOrChanged, configmap,
		pod, false); len(got) != 0 {
		t.Errorf("config edit and a missing file: %v, want none", got)
	}
}

func TestClusterCallSignaturesNameAServiceOrAPrivateAddress(t *testing.T) {
	cases := map[string]bool{
		"dial tcp pg.data.svc.cluster.local:5432: refused":    true,
		"proxyconnect tcp: dial tcp proxy.egress.svc:3128":    true,
		"error: connect econnrefused (dial tcp 10.96.4.7:80)": true,
		"dial tcp db.example.com:5432: connection refused":    false,
		"panic: license check failed for tenant #":            false,
		"dial tcp localhost:5432: connection refused":         false,
		"Get http://127.0.0.1:8080/ping: connection refused":  false,
		"dial tcp 52.1.2.3:443: i/o timeout":                  false,
	}
	for name, want := range cases {
		id := inventory.CoreID(KindFailureSignature, "", name)
		if got := namesClusterCall(id); got != want {
			t.Errorf("namesClusterCall(%q) = %v, want %v", name, got,
				want)
		}
	}
}

// A candidate that covers a failure through a row of its own, with no
// unreadable kind behind it, has its own proof: only the failure that
// no row explains is set aside.
func TestHiddenUpstreamNeedsEveryCoverToRestOnTheKind(t *testing.T) {
	f := newFixture(t)
	v := newView(hide(f.snapshot(), calledKinds...))
	cover := func(row string) coverage {
		return coverage{match: rowMatch{row: Row{Name: row}}}
	}
	candidate := func(rows map[string]string) *candidate {
		c := &candidate{id: inventory.CoreID(kube.KindAPIService, "", "a"),
			covers: map[inventory.EntityID]coverage{}}
		for name, row := range rows {
			c.setCover(inventory.CoreID(kube.KindHPA, "shop", name),
				cover(row))
		}
		return c
	}
	cases := []struct {
		name string
		rows map[string]string
		want bool
	}{
		{"every cover rests on it", map[string]string{
			"a": "metrics-api-down", "b": "metrics-api-down"}, true},
		{"one cover is its own", map[string]string{
			"a": "metrics-api-down", "b": "quota-exhausted"}, false},
		{"the failure itself is set aside", map[string]string{
			"a": "metrics-api-down", "b": selfRow.Name}, true},
		{"nothing rests on it", map[string]string{
			"a": selfRow.Name}, false},
	}
	for _, tc := range cases {
		c := candidate(tc.rows)
		if got := v.blindToHiddenUpstream(c, nil, 0.8); got != tc.want {
			t.Errorf("%s: blind = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A tool whose spec names whether it makes a Secret or a ConfigMap may
// make the missing Secret as well as one that always makes a Secret.
func TestSecretMakersIncludeSpecNamedMakes(t *testing.T) {
	for _, kind := range []inventory.Kind{"fieldexport", "certificate"} {
		if !slices.Contains(secretMakerKinds, kind) {
			t.Errorf("secretMakerKinds misses %s: %v", kind,
				secretMakerKinds)
		}
	}
}
