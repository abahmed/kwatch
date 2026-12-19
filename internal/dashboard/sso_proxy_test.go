package dashboard

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

const (
	trustedPeer   = "192.0.2.10:4000"
	untrustedPeer = "198.51.100.5:4000"
	assertionHdr  = "Cf-Access-Jwt-Assertion"
	assertionAud  = "app-aud-tag"
)

// proxyRig serves the dashboard behind an authenticating proxy.
type proxyRig struct {
	idp *fakeIdP
	h   http.Handler
}

func newProxyRig(
	t *testing.T, mode string, edit func(*Options, *ProxyOptions),
) *proxyRig {
	t.Helper()
	idp := newFakeIdP(t)
	po := &ProxyOptions{Mode: mode, Header: assertionHdr,
		JWKSURL: idp.srv.URL + "/keys", Audience: assertionAud,
		Issuer: idp.srv.URL}
	if mode == "header" {
		po = &ProxyOptions{Mode: mode, Header: "X-Auth-Request-Email",
			GroupsHeader: "X-Auth-Request-Groups"}
	}
	opts := Options{TrustedProxies: []string{"192.0.2.0/24"},
		Auth: AuthOptions{Allow: allowExample}}
	if mode == "header" {
		// Header mode trusts single addresses only (sso_peers.go).
		opts.TrustedProxies = []string{"192.0.2.10"}
	}
	if edit != nil {
		edit(&opts, po)
	}
	opts.Auth.Proxy = po
	s := NewServer(opts, ssoClock())
	s.SetCredentials("api-token", "ABCD-EFGH-JKLM-NPQR")
	return &proxyRig{idp: idp, h: s.Handler()}
}

func (p *proxyRig) request(
	peer, header, value string,
) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
	req.RemoteAddr = peer
	req.Header.Set("X-Forwarded-Proto", "https")
	if header != "" {
		req.Header.Set(header, value)
	}
	w := httptest.NewRecorder()
	p.h.ServeHTTP(w, req)
	return w
}

// assertion signs the claims a proxy would add, with the IdP's key.
func (p *proxyRig) assertion(edit func(c map[string]any)) string {
	claims := map[string]any{"iss": p.idp.srv.URL, "aud": []string{assertionAud},
		"email": "Carol@Example.com", "exp": ssoNow.Add(time.Hour).Unix(),
		"iat": ssoNow.Unix(), "sub": "c-1"}
	if edit != nil {
		edit(claims)
	}
	return signRS256(p.idp.key, p.idp.kid, claims)
}

func TestProxyAssertionFromATrustedPeer(t *testing.T) {
	logs := captureLog(t)
	rig := newProxyRig(t, "assertion", nil)
	w := rig.request(trustedPeer, assertionHdr, rig.assertion(nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d %s", w.Code, w.Body)
	}
	var me meResponse
	_ = json.Unmarshal(w.Body.Bytes(), &me)
	if me.Email != "carol@example.com" || me.Method != MethodProxy ||
		me.CanSignOut {
		t.Fatalf("me = %+v", me)
	}
	again := rig.request(trustedPeer, assertionHdr, rig.assertion(nil))
	if got := again.Code; got != 200 {
		t.Fatalf("second request = %d", got)
	}
	if n := strings.Count(logs.String(), "dashboard sign-in"); n != 1 {
		t.Fatalf("sign-in logged %d times for two requests, want 1", n)
	}
	mustContain(t, logs.String(), "carol@example.com")
}

// The same assertion from a peer that is not a trusted proxy is
// ignored, as is a header from no one.
func TestProxyHeadersFromOtherPeersAreIgnored(t *testing.T) {
	for _, mode := range []string{"assertion", "header"} {
		rig := newProxyRig(t, mode, nil)
		header, value := assertionHdr, rig.assertion(nil)
		if mode == "header" {
			header, value = "X-Auth-Request-Email", "carol@example.com"
		}
		if got := rig.request(untrustedPeer, header, value).Code; got !=
			http.StatusUnauthorized {
			t.Fatalf("%s from an untrusted peer = %d, want 401", mode, got)
		}
		if got := rig.request(trustedPeer, header, value).Code; got !=
			http.StatusOK {
			t.Fatalf("%s from a trusted peer = %d, want 200", mode, got)
		}
	}
}

func TestProxyRefusesBadAssertions(t *testing.T) {
	cases := map[string]func(c map[string]any){
		"wrong audience": func(c map[string]any) {
			c["aud"] = []string{"another-app"}
		},
		"wrong issuer": func(c map[string]any) {
			c["iss"] = "https://evil.example.net"
		},
		"expired": func(c map[string]any) {
			c["exp"] = ssoNow.Add(-time.Second).Unix()
		},
		"no expiry": func(c map[string]any) { delete(c, "exp") },
		"no email":  func(c map[string]any) { delete(c, "email") },
		"not allowed": func(c map[string]any) {
			c["email"] = "mallory@evil.example.net"
		},
	}
	for name, edit := range cases {
		rig := newProxyRig(t, "assertion", nil)
		got := rig.request(trustedPeer, assertionHdr, rig.assertion(edit))
		if got.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, got.Code)
		}
	}
	rig := newProxyRig(t, "assertion", nil)
	other := newFakeIdP(t)
	forged := signRS256(other.key, rig.idp.kid, map[string]any{
		"iss": rig.idp.srv.URL, "aud": assertionAud,
		"email": "carol@example.com", "exp": ssoNow.Add(time.Hour).Unix()})
	for name, tok := range map[string]string{"wrong signature": forged,
		"garbage": "a.b.c", "empty": " "} {
		if got := rig.request(trustedPeer, assertionHdr, tok).Code; got !=
			http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, got)
		}
	}
}

// A refusal of a verified person is logged with who and why.
func TestProxyRefusalIsLoggedWithTheEmail(t *testing.T) {
	logs := captureLog(t)
	rig := newProxyRig(t, "assertion", nil)
	rig.request(trustedPeer, assertionHdr, rig.assertion(func(c map[string]any) {
		c["email"] = "mallory@evil.example.net"
	}))
	mustContain(t, logs.String(), "mallory@evil.example.net")
	mustContain(t, logs.String(), `method="proxy"`)
}

// Plain header mode believes the header only from a trusted proxy, and
// there is none without dashboard.trustedProxies: the header is then
// worth nothing from anyone.
func TestPlainHeaderModeNeedsTrustedProxies(t *testing.T) {
	rig := newProxyRig(t, "header", func(o *Options, _ *ProxyOptions) {
		o.TrustedProxies = nil
	})
	for _, peer := range []string{trustedPeer, untrustedPeer, "127.0.0.1:1"} {
		got := rig.request(peer, "X-Auth-Request-Email", "carol@example.com")
		if got.Code != http.StatusUnauthorized {
			t.Fatalf("%s with no trustedProxies = %d, want 401", peer,
				got.Code)
		}
	}
}

func TestPlainHeaderGroups(t *testing.T) {
	rig := newProxyRig(t, "header", func(o *Options, _ *ProxyOptions) {
		o.Auth.Allow = AllowRules{Groups: []string{"sre"}}
	})
	req := func(groups string) int {
		r := httptest.NewRequest(http.MethodGet, "/api/me", nil)
		r.RemoteAddr = trustedPeer
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("X-Auth-Request-Email", "carol@example.com")
		r.Header.Set("X-Auth-Request-Groups", groups)
		w := httptest.NewRecorder()
		rig.h.ServeHTTP(w, r)
		return w.Code
	}
	if req("dev, sre") != http.StatusOK || req("dev") != http.StatusUnauthorized {
		t.Fatal("the groups header does not decide")
	}
}

// The signed-out answer of a visitor behind a proxy that names nobody
// is the ordinary one.
func TestProxyWithNoHeaderIsAnAnonymousVisitor(t *testing.T) {
	rig := newProxyRig(t, "assertion", nil)
	req := httptest.NewRequest(http.MethodGet, "/api/session", nil)
	req.RemoteAddr = trustedPeer
	req.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	rig.h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
}

func signRS256(key any, kid string, claims map[string]any) string {
	opts := (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid)
	signer, err := jose.NewSigner(jose.SigningKey{
		Algorithm: jose.RS256, Key: key}, opts)
	if err != nil {
		panic(err)
	}
	payload, _ := json.Marshal(claims)
	obj, err := signer.Sign(payload)
	if err != nil {
		panic(err)
	}
	raw, _ := obj.CompactSerialize()
	return raw
}

// ---- AWS ALB ----

// AWS names its keys with UUIDs.
const (
	albKID      = "7e5b6a3f-0e0a-4d5b-8a8b-6a1c4a0e4d2f"
	albOtherKID = "11111111-2222-3333-4444-555555555555"
)

// albClient is the OIDC client ID of the authenticate rule.
const albClient = "client-1"

const albSigner = "arn:aws:elasticloadbalancing:eu-west-1:111122223333:" +
	"loadbalancer/app/kwatch/50dc6c495c0c9188"

// albToken builds a token as an ALB does: ES256 over the text with its
// base64 padding. padSig says whether the signature is padded too.
func albToken(key *ecdsa.PrivateKey, kid, signer string,
	claims map[string]any) string {
	return albSign(key, map[string]any{"typ": "JWT", "kid": kid,
		"alg": "ES256", "iss": "https://idp.example.com",
		"client": albClient, "signer": signer}, claims)
}

func newALBRig(t *testing.T) (*proxyRig, *ecdsa.PrivateKey, *int) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&key.PublicKey)
	fetches := new(int)
	mux := http.NewServeMux()
	mux.HandleFunc("/keys/", func(w http.ResponseWriter, r *http.Request) {
		*fetches++
		if r.URL.Path != "/keys/"+albKID {
			http.NotFound(w, r)
			return
		}
		_ = pem.Encode(w, &pem.Block{Type: "PUBLIC KEY", Bytes: der})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	rig := newProxyRig(t, "assertion", func(o *Options, p *ProxyOptions) {
		p.Header = "X-Amzn-Oidc-Data"
		p.JWKSURL, p.Audience, p.Issuer = "", "", ""
		p.KeyURL = srv.URL + "/keys/{kid}"
		p.Signer = albSigner
		p.Issuer, p.Audience = "https://idp.example.com", albClient
	})
	return rig, key, fetches
}

func albClaims() map[string]any {
	return map[string]any{"sub": "s", "email": "dave@example.com",
		"exp": ssoNow.Add(time.Minute).Unix(), "iss": "https://idp.example.com"}
}

func TestALBAssertionWithPaddingVerifies(t *testing.T) {
	rig, key, fetches := newALBRig(t)
	tok := albToken(key, albKID, albSigner, albClaims())
	if got := rig.request(trustedPeer, "X-Amzn-Oidc-Data", tok).Code; got != 200 {
		t.Fatalf("status = %d", got)
	}
	rig.request(trustedPeer, "X-Amzn-Oidc-Data", tok)
	if *fetches != 1 {
		t.Fatalf("the key was fetched %d times, want once", *fetches)
	}
}

func TestALBAssertionRefusals(t *testing.T) {
	rig, key, _ := newALBRig(t)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	expired := albClaims()
	expired["exp"] = ssoNow.Add(-time.Second).Unix()
	cases := map[string]string{
		"wrong signer":    albToken(key, albKID, "arn:other", albClaims()),
		"wrong key":       albToken(other, albKID, albSigner, albClaims()),
		"unknown kid":     albToken(key, albOtherKID, albSigner, albClaims()),
		"kid with a path": albToken(key, "../x", albSigner, albClaims()),
		"expired":         albToken(key, albKID, albSigner, expired),
	}
	for name, tok := range cases {
		if got := rig.request(trustedPeer, "X-Amzn-Oidc-Data", tok).Code; got !=
			http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, got)
		}
	}
	if got := rig.request(untrustedPeer, "X-Amzn-Oidc-Data",
		albToken(key, albKID, albSigner, albClaims())).Code; got != 401 {
		t.Errorf("untrusted peer: status %d, want 401", got)
	}
}
