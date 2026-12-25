package detectors

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ServiceAddress detects a running pod whose own settings hold an address
// that cannot work, read from the objects alone: the program need not log
// anything. Either the setting names a port its Service does not have, or
// it names no Service while the same setting of another workload names
// one that exists. A name nobody else spells differently is not enough: a
// program may never use an optional address.
type ServiceAddress struct{}

// Name implements detection.Detector.
func (ServiceAddress) Name() string { return "service-address" }

// serviceAddressWait is how long a pod runs before its settings are
// judged: a program that uses the address reports it itself by then,
// and its own words say more.
const serviceAddressWait = 4*time.Minute + 30*time.Second

// serviceAddressFresh is how long a wrong address of a new revision is
// news. A workload that has run longer with it lives with it.
const serviceAddressFresh = time.Hour

// Kinds implements detection.Detector.
func (ServiceAddress) Kinds() []inventory.Kind {
	return []inventory.Kind{kube.KindPod}
}

// Detect implements detection.Detector.
func (ServiceAddress) Detect(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	settings := kube.ServiceSettings(e)
	created := timestamp(e, kube.AttrCreated)
	// The wait comes first: it asks to look again at its end.
	crossed := kube.CrossedRoutes(ctx.Model, e)
	if len(settings)+len(crossed) == 0 ||
		!ctx.Synced(kube.KindService) ||
		!sustained(ctx, "service-address", created, serviceAddressWait) ||
		text(e, kube.AttrPhase) != "Running" {
		return nil
	}
	for _, s := range settings {
		words := unservedPortWords(ctx, s)
		if words == "" {
			words = otherSpellingWords(ctx, e.ID, s)
		}
		if words != "" {
			return []detection.Finding{{
				Reason:   reasons.ServiceAddressWrong,
				Severity: detection.Warning, Since: created,
				Health: detection.Degraded,
				Normal: addressNormality(ctx, e.ID, created),
				Summary: "has a wrong address in its setting " +
					s.Name + ": " + words}}
		}
	}
	if len(crossed) > 0 {
		return []detection.Finding{crossedRoute(ctx, e.ID, created,
			crossed[0])}
	}
	return nil
}

// crossedRoute reports a gateway route that leads to another route's
// Service: nothing errs, the wrong program answers.
func crossedRoute(
	ctx detection.Context, pod inventory.EntityID, created time.Time,
	c kube.CrossedRoute,
) detection.Finding {
	normal := addressNormality(ctx, pod, created)
	if len(ctx.Model.Changes(c.ConfigMap,
		ctx.Now.Add(-serviceAddressFresh))) > 0 {
		normal = detection.NormalUnjudged
	}
	target := "Service " + c.Target.Name
	if !ctx.Model.Exists(c.Target) {
		target += ", which does not exist"
	}
	return detection.Finding{
		Reason:   reasons.ServiceAddressWrong,
		Severity: detection.Warning, Since: created,
		Health: detection.Degraded, Normal: normal,
		Summary: "routes " + c.Name + " to " + target +
			", while no route leads to Service " + c.Own.Name +
			" (ConfigMap " + c.ConfigMap.Name + ")",
	}
}

// addressNormality is usual once the pod's revision is no longer new.
// The revision counts, not the pod: a drain replaces old pods too.
func addressNormality(
	ctx detection.Context, pod inventory.EntityID, created time.Time,
) detection.Normality {
	if owner, ok := inventory.Owner(ctx.Model, pod); ok {
		e, exists := ctx.Model.Entity(owner)
		if at := timestamp(e, kube.AttrCreated); exists &&
			!at.IsZero() && at.Before(created) {
			created = at
		}
	}
	if ctx.Now.Sub(created) >= serviceAddressFresh {
		return detection.NormalUsual
	}
	return detection.NormalUnjudged
}

// unservedPortWords says that the setting's Service lacks its port.
func unservedPortWords(
	ctx detection.Context, s kube.ServiceSetting,
) string {
	service, ok := ctx.Model.Entity(s.Service)
	if !ok || s.Port == 0 {
		return ""
	}
	ports, known := kube.ServicePortNumbers(service)
	if !known || slices.Contains(ports, s.Port) {
		return ""
	}
	served := make([]string, len(ports))
	for i, port := range ports {
		served[i] = strconv.Itoa(port)
	}
	return "Service " + s.Service.Name + " serves port " +
		strings.Join(served, ", ") + ", not " + strconv.Itoa(s.Port)
}

// otherSpellingWords says that no Service has the setting's name while
// the same setting of another workload in the namespace names one that
// exists and has its port.
func otherSpellingWords(
	ctx detection.Context, pod inventory.EntityID, s kube.ServiceSetting,
) string {
	if ctx.Model.Exists(s.Service) {
		return ""
	}
	own := inventory.TopOwner(ctx.Model, pod)
	for _, id := range ctx.Model.EntitiesIn(kube.KindPod, pod.Namespace) {
		owner := inventory.TopOwner(ctx.Model, id)
		other, ok := ctx.Model.Entity(id)
		if !ok || owner == own {
			continue
		}
		for _, o := range kube.ServiceSettings(other) {
			if o.Name == s.Name && ctx.Model.Exists(o.Service) &&
				unservedPortWords(ctx, o) == "" {
				return "Service " + s.Service.Name +
					" does not exist, while " + owner.Name +
					" uses " + o.Service.Name
			}
		}
	}
	return ""
}
