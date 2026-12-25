package compose

import (
	"strings"

	"github.com/abahmed/kwatch/internal/inventory"
	"github.com/abahmed/kwatch/internal/rootcause"
)

// meshPolicyNames are the policy kinds as their products write them.
var meshPolicyNames = map[inventory.Kind]string{
	"authorizationpolicy":            "AuthorizationPolicy",
	"server":                         "Server",
	"serverauthorization":            "ServerAuthorization",
	"meshtlsauthentication":          "MeshTLSAuthentication",
	"networkauthentication":          "NetworkAuthentication",
	"ciliumnetworkpolicy":            "CiliumNetworkPolicy",
	"ciliumclusterwidenetworkpolicy": "CiliumClusterwideNetworkPolicy",
}

// meshCall reads the denied call and names the policy from the finer
// mode explain gives: "DeniesCall.orders:8080.istio".
func meshCall(cause *rootcause.CauseRecord) (call, policy string) {
	_, rest, _ := strings.Cut(string(cause.Mode), ".")
	product := ""
	if i := strings.LastIndex(rest, "."); i >= 0 {
		rest, product = rest[:i], rest[i+1:]
	}
	names := map[string]string{"istio": "Istio", "linkerd": "Linkerd",
		"cilium": "Cilium"}
	kind := meshPolicyNames[cause.Root.Kind]
	if product == "cilium" {
		// The kind already names the product.
		return rest, kind
	}
	return rest, names[product] + " " + kind
}
