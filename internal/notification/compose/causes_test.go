package compose

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
	"github.com/abahmed/kwatch/internal/rootcause"
	"github.com/abahmed/kwatch/internal/rootcause/explain"
)

// TestCauseWordsCoverEveryRow keeps the wording table complete: a new
// explain row must say in plain English what it blames.
func TestCauseWordsCoverEveryRow(t *testing.T) {
	for _, row := range explain.Table() {
		if _, ok := causeWords[row.Name]; !ok {
			t.Errorf("row %q has no entry in causeWords", row.Name)
		}
	}
}

// TestCausePhraseNeverShowsIdentifiers checks a cause without findings
// is worded from the table, never from explain's summary.
func TestCausePhraseNeverShowsIdentifiers(t *testing.T) {
	cart := inventory.CoreID(kube.KindDeployment, "shop", "cart")
	secret := inventory.CoreID(kube.KindSecret, "shop", "db")
	cases := map[string]struct {
		cause   rootcause.CauseRecord
		subject inventory.EntityID
		want    string
	}{
		"missing secret": {rootcause.CauseRecord{
			Rule: "config-missing-or-changed", Mode: explain.ModeMissing,
			Root: secret, Summary: "secret db (Missing) explains 2 failures"},
			cart, "secret db does not exist"},
		"own memory limit": {rootcause.CauseRecord{
			Rule: "memory-limit-too-low", Mode: explain.ModeMemoryTooLow,
			Root: cart, Summary: "deployment cart " +
				"(Config.MemoryLimitTooLow) explains 2 failures"},
			cart, "its memory limit is too low for normal use"},
		"registry credentials": {rootcause.CauseRecord{
			Rule: "registry-refuses", Mode: "Auth",
			Root:    inventory.CoreID(kube.KindRegistry, "", "r.example"),
			Summary: "registry r.example (Auth) explains 3 failures"},
			cart, "registry r.example rejects the credentials"},
		"registry rate limit": {rootcause.CauseRecord{
			Rule: "registry-refuses", Mode: "RateLimit",
			Root: inventory.CoreID(kube.KindRegistry, "", "r.example")},
			cart, "registry r.example is rate limiting pulls"},
		"registry unreachable": {rootcause.CauseRecord{
			Rule: "registry-refuses", Mode: "Unreachable",
			Root: inventory.CoreID(kube.KindRegistry, "", "r.example")},
			cart, "registry r.example cannot be reached"},
		"registry certificate": {rootcause.CauseRecord{
			Rule: "registry-refuses", Mode: "TLS",
			Root: inventory.CoreID(kube.KindRegistry, "", "r.example")},
			cart, "registry r.example presents a certificate that is " +
				"not trusted"},
		"scheduling": {rootcause.CauseRecord{Rule: "scheduler-capacity",
			Root: inventory.CoreID(rootcause.KindScheduling, "",
				"Insufficient cpu")}, cart, "no node has enough cpu"},
		"full claim": {rootcause.CauseRecord{Rule: "claim-not-usable",
			Mode: detection.ModeVolumeFull,
			Root: inventory.CoreID(kube.KindPVC, "shop", "data"),
			Summary: "persistentvolumeclaim data (VolumeFull) explains " +
				"2 failures"}, cart, "volume claim data is out of space"},
		"webhook timing out": {rootcause.CauseRecord{Rule: "webhook-rejects",
			Mode: explain.ModeWebhookTimeout,
			Root: inventory.CoreID(kube.KindValidatingHook, "", "p"),
			Summary: "validatingwebhookconfiguration p (Webhook.Timeout) " +
				"explains 2 failures"},
			cart, "validating webhook p times out on every call"},
		"autoscaling ceiling": {rootcause.CauseRecord{
			Rule: "autoscaling-limit",
			Root: inventory.CoreID(kube.KindHPA, "shop", "cart")}, cart,
			"autoscaler cart has reached its autoscaling limit"},
		"unknown row": {rootcause.CauseRecord{Rule: "new-row", Mode: "Odd",
			Root: secret, Summary: "secret db (Odd) explains 1 failure"},
			cart, "secret db is failing"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := causePhrase(&c.cause, c.subject)
			if got != c.want {
				t.Errorf("causePhrase = %q, want %q", got, c.want)
			}
			if strings.Contains(got, "explains") ||
				strings.Contains(got, "(") {
				t.Errorf("identifier leaked: %q", got)
			}
		})
	}
}

// TestProofWordsReadLikePeople words each kind of evidence from its
// code and numbers.
func TestProofWordsReadLikePeople(t *testing.T) {
	cases := map[string]struct {
		proof rootcause.Proof
		want  string
	}{
		"every error": {rootcause.Proof{
			Code: rootcause.ProofErrorsName, Count: 3, Total: 3},
			"every error mentions it"},
		"some errors": {rootcause.Proof{
			Code: rootcause.ProofErrorsName, Count: 1, Total: 2},
			"one of the two errors mentions it"},
		"changed fields": {rootcause.Proof{Code: rootcause.ProofChanged,
			Fields: []string{"spec.selector"}},
			"its selector changed shortly before"},
		"changed": {rootcause.Proof{Code: rootcause.ProofChanged},
			"it changed shortly before"},
		"created": {rootcause.Proof{Code: rootcause.ProofCreated},
			"it was created shortly before"},
		"timing": {rootcause.Proof{Code: rootcause.ProofBeganBefore}, ""},
		"baseline": {rootcause.Proof{Code: rootcause.ProofBaseline,
			Count: 80}, "it deviates 80% from its baseline"},
		"written by hand": {rootcause.Proof{
			Text: "only the new revision fails"},
			"only the new revision fails"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if got := proofWords(c.proof); got != c.want {
				t.Errorf("proofWords = %q, want %q", got, c.want)
			}
		})
	}
}

// TestCountedProofSaysWhatWasCounted words the counts of what fails
// behind a cause by what explain counted: pods or nodes as dependents,
// and apps only when every failing object is an app.
func TestCountedProofSaysWhatWasCounted(t *testing.T) {
	cases := map[string]struct {
		got, want string
	}{
		"every dependent": {dependentWords(kube.KindSecret, 2, 2),
			"every app that uses it is failing"},
		"only dependent": {dependentWords(kube.KindSecret, 1, 1),
			"the one app that uses it is failing"},
		"some pods": {dependentWords(kube.KindNetworkPolicy, 2, 3),
			"two of the three pods that use it are failing"},
		"some own pods": {dependentWords(kube.KindStatefulSet, 1, 3),
			"one of its three pods is failing"},
		"some pods on a node": {dependentWords(kube.KindNode, 2, 9),
			"two of the nine pods on it are failing"},
		"every node of a pool": {dependentWords(kube.KindNodePool, 3, 3),
			"every node in it is failing"},
		"some nodes of a zone": {dependentWords(kube.KindZone, 2, 5),
			"two of the five nodes in it are failing"},
		"apps meet": {meetWords(3, failedApps{users: 3}),
			"all three failing apps use it"},
		"two apps meet": {meetWords(2, failedApps{users: 2}),
			"both failing apps use it"},
		"root and apps meet": {meetWords(3,
			failedApps{users: 2, rootToo: true}),
			"all three failing apps use it"},
		"objects meet": {meetWords(4, failedApps{users: -1}),
			"all four failing objects have it in common"},
		"apps and an object meet": {meetWords(3, failedApps{users: 2}),
			"all three failing objects have it in common"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.got != c.want {
				t.Errorf("got %q, want %q", c.got, c.want)
			}
		})
	}
}
