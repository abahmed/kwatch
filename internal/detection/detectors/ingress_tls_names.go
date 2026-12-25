package detectors

import (
	"strings"

	"github.com/abahmed/kwatch/internal/detection"
	"github.com/abahmed/kwatch/internal/detection/reasons"
	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/inventory/kube"
)

// ingressTLSNames reports a host an Ingress serves with a certificate
// that is for other names: browsers and clients refuse it. It waits for
// the digest, because a proxy in front may hold the certificate clients
// see.
func ingressTLSNames(
	ctx detection.Context, e inventory.Entity,
) []detection.Finding {
	served := text(e, kube.AttrIngressTLSHosts)
	if ctx.Model == nil || served == "" {
		return nil
	}
	for entry := range strings.SplitSeq(served, ";") {
		name, hosts, _ := strings.Cut(entry, "=")
		secret, ok := ctx.Model.Entity(
			inventory.CoreID(kube.KindSecret, e.ID.Namespace, name))
		names := text(secret, kube.AttrCertNames)
		if !ok || names == "" {
			continue
		}
		for host := range strings.SplitSeq(hosts, ",") {
			if host == "" || kube.CertCovers(names, host) {
				continue
			}
			if !sustained(ctx, "tls-names/"+name, e.FirstSeen,
				DefaultTLSSecretGrace) {
				return nil
			}
			return []detection.Finding{{
				Reason:   reasons.IngressTLSNameMismatch,
				Severity: detection.Info,
				Summary: "Ingress serves " + host + " with the " +
					"certificate of Secret " + name + ", which is for " +
					certNameWords(names),
			}}
		}
	}
	return nil
}

// certNameWords is the first names of a certificate, in words.
func certNameWords(names string) string {
	list := strings.Split(names, ",")
	if len(list) > 2 {
		return strings.Join(list[:2], ", ") + " and others"
	}
	return strings.Join(list, " and ")
}
