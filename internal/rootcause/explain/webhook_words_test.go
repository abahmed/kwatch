package explain

import (
	"strings"
	"testing"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

const (
	conversionFailure = "Internal error occurred: conversion webhook " +
		"for acme.example/v1, Kind=Widget failed: Post \"https://" +
		"widget-conversion.acme.svc:443/convert?timeout=30s\": dial tcp " +
		"10.96.4.2:443: connect: connection refused"
	authorizerFailure = "Failed to make webhook authorizer request: " +
		"Post \"https://authz.example:8443/authorize\": context " +
		"deadline exceeded"
)

// The API server's words for a conversion or an authorization webhook
// that failed are webhook errors too; a name or a log line that only
// holds the words is not.
func TestWebhookSignalReadsConversionAndAuthorizerFailures(t *testing.T) {
	for _, tt := range []struct {
		text string
		want bool
	}{
		{conversionFailure, true},
		{"conversion webhook for acme.example/v2, Kind=Widget returned " +
			"invalid converted object at index 0: invalid kind", true},
		{authorizerFailure, true},
		{"webhook subject access review returned both allow and deny " +
			"response", true},
		{"starting conversion webhook for widgets.acme.example", false},
		{"registering conversion webhook for kind Widget failed over " +
			"to the next replica", false},
		{"authorizer webhook-proxy ready", false},
	} {
		if got := hasSignal(SignalWebhook, tt.text); got != tt.want {
			t.Errorf("%q = %v, want %v", tt.text, got, tt.want)
		}
	}
}

// A create refused because a conversion or an authorization webhook
// failed, naming no admission webhook, was not refused by an admission
// webhook, even one that fails closed.
func TestOtherWebhookKindRulesOutAnAdmissionWebhook(t *testing.T) {
	f := newFixture(t)
	hook := inventory.CoreID(kube.KindValidatingHook, "", "policy")
	f.attrs(hook, map[string]inventory.Value{
		kube.AttrWebhookNames:  inventory.Text("validate.example.com"),
		kube.AttrFailurePolicy: inventory.Text("Fail")})
	v := newView(f.snapshot())
	for _, text := range []string{conversionFailure, authorizerFailure} {
		if !v.otherWebhook(hook, strings.ToLower(text)) {
			t.Errorf("%q is read as the admission webhook's", text)
		}
	}
	named := "failed calling webhook \"validate.example.com\": " +
		strings.ToLower(conversionFailure)
	if v.otherWebhook(hook, named) {
		t.Error("a text that names the admission webhook rules it out")
	}
}
