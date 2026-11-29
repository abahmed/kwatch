package detectors

import (
	"slices"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// Ties of a member to the absent backend of a webhook call, weakest
// first: none, a shared installation or CA Secret, a name after the
// controller or the Service, or member is part of the call itself.
const (
	tieNone = iota
	tieShared
	tieNamed
	tieDirect
)

// leftBehindBy is how strongly member belongs with the absent backend
// service of the webhook config, run by controller (the Service itself
// when no workload is left). A namespace holds the objects of many
// installations, so being there is not enough; one of these is, the
// strongest first:
//   - member is the webhook, the Service or the controller;
//   - member is named after the controller or the Service, without
//     its role word ("policy-tls" beside "policy-webhook");
//   - member and one of them carry the same installation name
//     (app.kubernetes.io/instance or part-of label, Helm release), or
//     member is the Secret cert-manager injects the webhook's CA from.
//
// One installation may run several backends: a webhook that calls one
// of them shares its release with the webhooks of the others, but it
// was left behind by the one it calls.
func leftBehindBy(
	ctx detection.Context,
	member, config, service, controller inventory.EntityID,
) int {
	backend := []inventory.EntityID{config, service, controller}
	if slices.Contains(backend, member) {
		return tieDirect
	}
	e, ok := ctx.Model.Entity(member)
	if !ok {
		return tieNone
	}
	if kube.NamedAfter(member.Name, controller.Name) ||
		kube.NamedAfter(member.Name, service.Name) {
		return tieNamed
	}
	for _, id := range backend {
		if other, ok := ctx.Model.Entity(id); ok && sameRelease(e, other) {
			return tieShared
		}
	}
	if caSecretOf(ctx, e, config) {
		return tieShared
	}
	return tieNone
}

// sameRelease reports two objects that name a common installation.
func sameRelease(a, b inventory.Entity) bool {
	names := releaseNames(b)
	for _, name := range releaseNames(a) {
		if slices.Contains(names, name) {
			return true
		}
	}
	return false
}

// releaseNames are the installation names e carries.
func releaseNames(e inventory.Entity) []string {
	raw := text(e, kube.AttrRelease)
	if raw == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

// caSecretOf reports the Secret that cert-manager injects the webhook's
// CA bundle from, directly or through the Certificate that writes it.
func caSecretOf(
	ctx detection.Context, secret inventory.Entity,
	config inventory.EntityID,
) bool {
	if secret.ID.Kind != kube.KindSecret {
		return false
	}
	hook, ok := ctx.Model.Entity(config)
	if !ok {
		return false
	}
	from := text(hook, kube.AttrCAFrom)
	switch {
	case from == "":
		return false
	case from == "secret:"+secret.ID.Namespace+"/"+secret.ID.Name:
		return true
	}
	cert := text(secret, kube.AttrCertificateName)
	return cert != "" && from == "certificate:"+cert
}
