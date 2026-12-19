package dashboard

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	emailHdr  = "X-Auth-Request-Email"
	groupsHdr = "X-Auth-Request-Groups"
	nameHdr   = "X-Auth-Request-User"
	secretHdr = "X-Kwatch-Proxy-Secret"
)

// call sends a request from the trusted peer with every header value
// given as one header line each, in order.
func (p *proxyRig) call(peer string, lines [][2]string) int {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.RemoteAddr = peer
	req.Header.Set("X-Forwarded-Proto", "https")
	for _, l := range lines {
		req.Header.Add(l[0], l[1])
	}
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, req)
	return w.Code
}

// A proxy that adds its header to the client's own leaves two values.
// kwatch cannot tell which is the proxy's, so it believes neither.
func TestProxyRefusesAHeaderWithTwoValues(t *testing.T) {
	logs := captureLog(t)
	rig := newProxyRig(t, "header", func(o *Options, p *ProxyOptions) {
		p.NameHeader = nameHdr
		o.Auth.Allow = AllowRules{Domains: []string{"example.com"},
			Groups: []string{"sre"}}
	})
	good := [][2]string{{emailHdr, "carol@example.com"}}
	if got := rig.call(trustedPeer, good); got != http.StatusOK {
		t.Fatalf("one value = %d, want 200", got)
	}
	cases := map[string][][2]string{
		"identity": {{emailHdr, "attacker@example.com"},
			{emailHdr, "carol@example.com"}},
		"identity, empty first": {{emailHdr, ""},
			{emailHdr, "carol@example.com"}},
		"groups": {{emailHdr, "carol@example.com"},
			{groupsHdr, "sre"}, {groupsHdr, "dev"}},
		"name": {{emailHdr, "carol@example.com"},
			{nameHdr, "a"}, {nameHdr, "b"}},
	}
	for name, lines := range cases {
		if got := rig.call(trustedPeer, lines); got !=
			http.StatusUnauthorized {
			t.Errorf("two %s values = %d, want 401", name, got)
		}
	}
	mustContain(t, logs.String(), "must replace the header")
}

func TestProxyAssertionRefusesTwoValues(t *testing.T) {
	rig := newProxyRig(t, "assertion", nil)
	one := rig.assertion(nil)
	if got := rig.call(trustedPeer, [][2]string{{assertionHdr, one}}); got !=
		http.StatusOK {
		t.Fatalf("one assertion = %d, want 200", got)
	}
	two := [][2]string{{assertionHdr, "junk"}, {assertionHdr, one}}
	if got := rig.call(trustedPeer, two); got != http.StatusUnauthorized {
		t.Fatalf("two assertions = %d, want 401", got)
	}
}

// The shared secret is checked whatever the mode, and the right one
// opens the door.
func TestProxySharedSecret(t *testing.T) {
	for _, mode := range []string{"header", "assertion"} {
		rig := newProxyRig(t, mode, func(_ *Options, p *ProxyOptions) {
			p.SecretHeader, p.Secret = secretHdr, "s3cret-from-the-proxy"
		})
		id := [2]string{emailHdr, "carol@example.com"}
		if mode == "assertion" {
			id = [2]string{assertionHdr, rig.assertion(nil)}
		}
		for name, lines := range map[string][][2]string{
			"no secret":     {id},
			"wrong secret":  {id, {secretHdr, "guess"}},
			"longer secret": {id, {secretHdr, "s3cret-from-the-proxy!"}},
			"two secrets": {id, {secretHdr, "s3cret-from-the-proxy"},
				{secretHdr, "s3cret-from-the-proxy"}},
		} {
			if got := rig.call(trustedPeer, lines); got !=
				http.StatusUnauthorized {
				t.Errorf("%s, %s mode = %d, want 401", name, mode, got)
			}
		}
		ok := [][2]string{id, {secretHdr, "s3cret-from-the-proxy"}}
		if got := rig.call(trustedPeer, ok); got != http.StatusOK {
			t.Errorf("right secret, %s mode = %d, want 200", mode, got)
		}
	}
}

func TestProxySecretHeaderAndSecretGoTogether(t *testing.T) {
	for _, o := range []ProxyOptions{
		{Mode: "header", Header: emailHdr, SecretHeader: secretHdr},
		{Mode: "header", Header: emailHdr, Secret: "x"},
	} {
		if _, err := newUserProxy(o, ssoClock()); err == nil {
			t.Errorf("%+v was accepted", o)
		}
	}
}

// Header mode believes a plain header, so a range of peers is not
// trusted: the sign-in stays off and says why. A signed assertion
// still takes a range.
func TestHeaderModeNeedsSingleAddressPeers(t *testing.T) {
	logs := captureLog(t)
	for _, peers := range [][]string{{"192.0.2.0/24"}, {"192.0.2.10",
		"192.0.2.0/30"}, {"2001:db8::/64"}} {
		rig := newProxyRig(t, "header", func(o *Options, _ *ProxyOptions) {
			o.TrustedProxies = peers
		})
		got := rig.call(trustedPeer, [][2]string{
			{emailHdr, "carol@example.com"}})
		if got != http.StatusUnauthorized {
			t.Errorf("header mode with %v = %d, want 401", peers, got)
		}
	}
	mustContain(t, logs.String(), "must be one address")
	for _, peers := range [][]string{{"192.0.2.10"}, {"192.0.2.10/32"}} {
		rig := newProxyRig(t, "header", func(o *Options, _ *ProxyOptions) {
			o.TrustedProxies = peers
		})
		got := rig.call(trustedPeer, [][2]string{
			{emailHdr, "carol@example.com"}})
		if got != http.StatusOK {
			t.Errorf("header mode with %v = %d, want 200", peers, got)
		}
	}
	rig := newProxyRig(t, "assertion", nil)
	if got := rig.call(trustedPeer, [][2]string{
		{assertionHdr, rig.assertion(nil)}}); got != http.StatusOK {
		t.Errorf("assertion mode with a range = %d, want 200", got)
	}
}

// A loopback proxy is allowed in header mode, with a warning: anyone
// who can port-forward to the pod can name any user.
func TestHeaderModeWarnsOfALoopbackProxy(t *testing.T) {
	logs := captureLog(t)
	rig := newProxyRig(t, "header", func(o *Options, _ *ProxyOptions) {
		o.TrustedProxies = []string{"127.0.0.1"}
	})
	got := rig.call("127.0.0.1:5000", [][2]string{
		{emailHdr, "carol@example.com"}})
	if got != http.StatusOK {
		t.Fatalf("loopback proxy = %d, want 200", got)
	}
	if !strings.Contains(logs.String(), "loopback address in header mode") {
		t.Fatalf("no loopback warning in %q", logs.String())
	}
	logs.Reset()
	newProxyRig(t, "assertion", func(o *Options, _ *ProxyOptions) {
		o.TrustedProxies = []string{"127.0.0.1"}
	})
	if strings.Contains(logs.String(), "loopback") {
		t.Fatal("an assertion proxy on loopback was warned about")
	}
}
