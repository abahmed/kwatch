package detectors

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// settingNamesMissing reports that a setting of the workload's own pods
// names the Service its log cannot find ("name.namespace"), and that no
// such Service exists. The two together are the proof: a name in the log
// alone may come from a list the program tries in turn, and a setting
// alone may never be used.
func settingNamesMissing(
	ctx detection.Context, workload inventory.EntityID, missing string,
) bool {
	name, namespace, _ := strings.Cut(missing, ".")
	service := inventory.CoreID(kube.KindService, namespace, name)
	if !ctx.Synced(kube.KindService) || ctx.Model.Exists(service) ||
		clusterDNSFailing(ctx) {
		return false
	}
	for _, s := range ownSettings(ctx, workload) {
		if s.Service == service {
			return true
		}
	}
	return false
}

// calledMissing is the Service, as "name.namespace", that a failing
// call's line names with its port as a setting of the workload's own pods
// does, and that does not exist. "" without one. A program that waits for
// its connection reports a timeout, not that the name is unknown.
func calledMissing(
	ctx detection.Context, workload inventory.EntityID, line string,
) string {
	if !ctx.Synced(kube.KindService) || clusterDNSFailing(ctx) {
		return ""
	}
	for _, s := range ownSettings(ctx, workload) {
		if s.Port != 0 && !ctx.Model.Exists(s.Service) &&
			namesAddress(line, s.Service, s.Port) {
			return s.Service.Name + "." + s.Service.Namespace
		}
	}
	return ""
}

// namesAddress reports a line that holds "service:port", with or without
// the rest of the Service's cluster name in between.
func namesAddress(
	line string, service inventory.EntityID, port int,
) bool {
	named := regexp.MustCompile(`(?:^|[^\w.-])` +
		regexp.QuoteMeta(service.Name) + `(?:\.` +
		regexp.QuoteMeta(service.Namespace) + `(?:\.svc[\w.-]*)?)?:` +
		strconv.Itoa(port) + `\b`)
	return named.MatchString(line)
}

// ownSettings are the addresses the settings of the workload's pods hold.
func ownSettings(
	ctx detection.Context, workload inventory.EntityID,
) []kube.ServiceSetting {
	var out []kube.ServiceSetting
	for _, id := range ctx.Model.EntitiesIn(kube.KindPod,
		workload.Namespace) {
		pod, ok := ctx.Model.Entity(id)
		if ok && inventory.TopOwner(ctx.Model, id) == workload {
			out = append(out, kube.ServiceSettings(pod)...)
		}
	}
	return out
}
