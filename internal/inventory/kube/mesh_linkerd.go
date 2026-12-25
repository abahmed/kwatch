package kube

import (
	"encoding/json"
	"strconv"

	"github.com/abahmed/kwatch/internal/inventory"
)

// Linkerd authorization, enforced by the destination's proxy, as in
// linkerd.io/2-edge/features/server-policy/: a Server on the port denies
// what no authorization lets through, HTTP with a 403 and anything else
// by refusing the connection. Without a Server the default inbound
// policy applies, which kwatch does not read.

const (
	kindServer         inventory.Kind = "server"
	kindServerAuthz    inventory.Kind = "serverauthorization"
	kindMeshTLSAuthn   inventory.Kind = "meshtlsauthentication"
	kindNetworkAuthn   inventory.Kind = "networkauthentication"
	kindNamespaceRef                  = "Namespace"
	kindServiceAccount                = "ServiceAccount"
)

type linkerdServer struct {
	PodSelector              *linkerdSelector `json:"podSelector"`
	ExternalWorkloadSelector json.RawMessage  `json:"externalWorkloadSelector"`
	Port                     json.RawMessage  `json:"port"`
	ProxyProtocol            string           `json:"proxyProtocol"`
	AccessPolicy             string           `json:"accessPolicy"`
}

type linkerdEngine struct{}

// Product implements PolicyEngine.
func (linkerdEngine) Product() string { return "linkerd" }

// Kinds implements PolicyEngine.
func (linkerdEngine) Kinds() []inventory.Kind {
	return []inventory.Kind{kindServer, kindServerAuthz,
		kindAuthorizationPolicy, kindMeshTLSAuthn, kindNetworkAuthn, KindPod}
}

func (linkerdEngine) judge(r inventory.Reader, c policyCall) Judgement {
	unknown := Judgement{Verdict: VerdictUnknown}
	if !c.to.has(linkerdProxy) {
		return unknown
	}
	server, spec, state := linkerdServerOn(r, c.to, c.port)
	switch {
	case state != triYes:
		return unknown
	case spec.AccessPolicy == "audit" ||
		spec.AccessPolicy == "all-unauthenticated":
		return Judgement{Verdict: VerdictAllowed}
	case spec.AccessPolicy != "" && spec.AccessPolicy != "deny":
		return unknown
	}
	authorized, deciding := linkerdAuthorized(r, c, server)
	switch authorized {
	case triYes:
		return Judgement{Verdict: VerdictAllowed}
	case triUnknown:
		return unknown
	}
	return Judgement{Verdict: VerdictDenied, ByOmission: true,
		Policies: append([]inventory.EntityID{server.ID}, deciding...),
		Signs:    linkerdSigns(spec)}
}

func linkerdSigns(s linkerdServer) DenialSign {
	switch s.ProxyProtocol {
	case "opaque", "TLS":
		return SignRefused
	case "HTTP/1", "HTTP/2", "gRPC":
		return SignForbidden
	}
	return SignRefused | SignForbidden
}

// linkerdServerOn is the Server on the destination's port. Unknown when
// one that selects the pod names its port, or cannot be read: it may be
// the one.
func linkerdServerOn(
	r inventory.Reader, to meshPod, port int,
) (server inventory.Entity, spec linkerdServer, found tri) {
	if port == 0 {
		return server, spec, triUnknown
	}
	for _, e := range policiesOf(r, linkerdGroup, kindServer,
		to.id.Namespace) {
		var doc struct {
			Spec linkerdServer `json:"spec"`
		}
		if _, ok := readSpec(e, &doc); !ok {
			return server, spec, triUnknown
		}
		switch doc.Spec.PodSelector.matches(to.labels) {
		case triNo:
			continue
		case triUnknown:
			return server, spec, triUnknown
		}
		var number int
		var name string
		switch {
		case json.Unmarshal(doc.Spec.Port, &number) == nil:
		case json.Unmarshal(doc.Spec.Port, &name) == nil:
			if number, _ = strconv.Atoi(name); number == 0 {
				return server, spec, triUnknown
			}
		}
		if number == port {
			return e, doc.Spec, triYes
		}
	}
	return server, spec, triNo
}
