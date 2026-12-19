package dashboard

import (
	"errors"

	"k8s.io/klog/v2"
)

// vetProxyPeers applies what header mode needs of dashboard.trustedProxies.
// A plain header is believed on the word of the peer alone, so every
// trusted entry must be a single address: a range lets any pod in it
// name any user. A range turns the proxy sign-in off (logged), never
// quietly believes it. A loopback entry is allowed, with a warning:
// everything on the pod, and anyone who can port-forward to it, speaks
// as the proxy. A signed assertion needs neither.
func (a *Auth) vetProxyPeers() {
	s := a.sso
	if s == nil || s.proxy == nil || s.proxy.verify != nil {
		return
	}
	for _, p := range a.trusted {
		if p.Bits() != p.Addr().BitLen() {
			klog.ErrorS(errors.New("dashboard.trustedProxies entry "+
				p.String()+" is a range"),
				"dashboard proxy sign-in is off: header mode believes a "+
					"plain header, so every trusted proxy must be one "+
					"address (/32 or /128)", "component", "dashboard-server")
			s.proxy = nil
			return
		}
		if p.Addr().IsLoopback() {
			klog.InfoS("WARNING: dashboard.trustedProxies lists a "+
				"loopback address in header mode: anything on this pod, "+
				"and anyone who can port-forward to it, can name any "+
				"user", "component", "dashboard-server",
				"entry", p.String())
		}
	}
}
