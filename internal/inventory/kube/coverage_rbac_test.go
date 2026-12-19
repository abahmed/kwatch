package kube

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildCoverageGivesTheRBACRuleOfARefusedKind(t *testing.T) {
	got := BuildCoverage(CoverageInput{
		Unavailable: []SourceStatus{
			{Resource: "secrets", Reason: ReasonPermissionDenied},
			{Resource: "events", Reason: ReasonPermissionDenied},
			{Resource: "leases", Group: "coordination.k8s.io",
				Reason: ReasonSyncPending},
		},
		Dynamic: DynamicStatus{Kinds: []DynamicKind{
			{Resource: "certificates.cert-manager.io",
				Reason: ReasonPermissionDenied},
			{Resource: "widgets.example.com", Reason: ReasonWatchBudget},
		}},
	})

	require.Len(t, got.Kinds.Unreadable, 3)
	i := slices.IndexFunc(got.Kinds.Unreadable, func(k KindGap) bool {
		return k.Kind == "certificates.cert-manager.io"
	})
	require.GreaterOrEqual(t, i, 0)
	cert := got.Kinds.Unreadable[i]
	assert.Equal(t, &RBACRule{APIGroups: []string{"cert-manager.io"},
		Resources: []string{"certificates"},
		Verbs:     []string{"list", "watch"}}, cert.Rule)
	assert.Nil(t, got.Kinds.Unsynced[0].Rule, "only refused kinds")
	assert.Nil(t, got.Kinds.NotWatched[0].Rule)

	assert.Equal(t, []RBACRule{
		{APIGroups: []string{""}, Resources: []string{"events", "secrets"},
			Verbs: []string{"list", "watch"}},
		{APIGroups: []string{"cert-manager.io"},
			Resources: []string{"certificates"},
			Verbs:     []string{"list", "watch"}},
	}, got.Kinds.MissingRules)

	raw, err := json.Marshal(got.Kinds.MissingRules[0])
	require.NoError(t, err)
	assert.JSONEq(t, `{"apiGroups":[""],"resources":["events","secrets"],`+
		`"verbs":["list","watch"]}`, string(raw))
}

func TestBuildCoverageHasNoMissingRulesWhenNothingIsRefused(t *testing.T) {
	got := BuildCoverage(CoverageInput{})
	assert.Nil(t, got.Kinds.MissingRules)
}

// A role rule asks for list and watch only, as the chart grants: the
// informers never get single objects.
func TestMissingRulesAskForListAndWatchOnly(t *testing.T) {
	got := BuildCoverage(CoverageInput{Dynamic: DynamicStatus{
		Kinds: []DynamicKind{{Resource: "widgets.example.com",
			Reason: ReasonPermissionDenied}},
	}})
	require.Len(t, got.Kinds.MissingRules, 1)
	assert.Equal(t, []string{"list", "watch"},
		got.Kinds.MissingRules[0].Verbs)
}

// Kinds named like credentials get no rule: kwatch never asks to be
// let read OAuth codes, tokens or keys.
func TestMissingRulesLeaveOutCredentialKinds(t *testing.T) {
	got := BuildCoverage(CoverageInput{Dynamic: DynamicStatus{
		Kinds: []DynamicKind{
			{Resource: "authcodes.example.com",
				Reason: ReasonPermissionDenied},
			{Resource: "authrequests.example.com",
				Reason: ReasonPermissionDenied},
			{Resource: "registryaccesstokens.example.io",
				Reason: ReasonPermissionDenied},
			{Resource: "signingkeys.example.com",
				Reason: ReasonPermissionDenied},
			{Resource: "widgets.example.com",
				Reason: ReasonPermissionDenied},
		},
	}})
	require.Len(t, got.Kinds.Unreadable, 5)
	for _, gap := range got.Kinds.Unreadable {
		if gap.Kind != "widgets.example.com" {
			assert.Nil(t, gap.Rule, gap.Kind)
		}
	}
	assert.Equal(t, []RBACRule{{APIGroups: []string{"example.com"},
		Resources: []string{"widgets"},
		Verbs:     []string{"list", "watch"}}}, got.Kinds.MissingRules)
}
