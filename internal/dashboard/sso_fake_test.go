package dashboard

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
)

// ssoNow is the clock of the single sign-on tests.
var ssoNow = time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)

const (
	fakeClientID     = "kwatch-dash"
	fakeClientSecret = "s3cret-value"
	fakeRedirect     = "https://kwatch.example.com/auth/oidc/callback"
)

// fakeIdP is an OpenID Connect provider: discovery, keys and a token
// endpoint that enforces PKCE. Its fields are the knobs a test turns to
// make a token wrong in one way.
type fakeIdP struct {
	srv  *httptest.Server
	key  *rsa.PrivateKey
	kid  string
	wait sync.Mutex

	// claims edits the claims of the next ID token.
	claims func(c map[string]any)
	// signKey and signKid sign with another key or name another key.
	signKey *rsa.PrivateKey
	signKid string

	codes    map[string]fakeCode
	verifier string
	pkceOK   bool
	secretOK bool
	exchange int
}

type fakeCode struct {
	challenge string
	nonce     string
}

func newFakeIdP(t *testing.T) *fakeIdP {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p := &fakeIdP{key: key, kid: "k1", codes: map[string]fakeCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("/keys", p.keys)
	mux.HandleFunc("/token", p.token)
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

func (p *fakeIdP) discovery(w http.ResponseWriter, _ *http.Request) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"issuer":                                p.srv.URL,
		"authorization_endpoint":                p.srv.URL + "/authorize",
		"token_endpoint":                        p.srv.URL + "/token",
		"jwks_uri":                              p.srv.URL + "/keys",
		"id_token_signing_alg_values_supported": []string{"RS256"},
	})
}

func (p *fakeIdP) keys(w http.ResponseWriter, _ *http.Request) {
	set := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
		Key: &p.key.PublicKey, KeyID: p.kid, Algorithm: "RS256",
		Use: "sig"}}}
	_ = json.NewEncoder(w).Encode(set)
}

// authorize is what the person does at the provider: it accepts the
// authorization request in location and returns the callback address
// the browser is sent back to, with a code and the state.
func (p *fakeIdP) authorize(t *testing.T, location string) string {
	t.Helper()
	u, err := url.Parse(location)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("client_id") != fakeClientID ||
		q.Get("response_type") != "code" ||
		q.Get("code_challenge_method") != "S256" ||
		q.Get("code_challenge") == "" || q.Get("nonce") == "" ||
		q.Get("state") == "" || q.Get("redirect_uri") != fakeRedirect {
		t.Fatalf("bad authorization request: %s", u.RawQuery)
	}
	code := "code-" + q.Get("state")[:8]
	p.wait.Lock()
	p.codes[code] = fakeCode{q.Get("code_challenge"), q.Get("nonce")}
	p.wait.Unlock()
	cb := url.Values{"code": {code}, "state": {q.Get("state")}}
	return "/auth/oidc/callback?" + cb.Encode()
}

// token enforces PKCE and the client secret, and answers with an ID
// token built from the knobs.
func (p *fakeIdP) token(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	p.wait.Lock()
	defer p.wait.Unlock()
	p.exchange++
	code, ok := p.codes[r.Form.Get("code")]
	delete(p.codes, r.Form.Get("code"))
	p.verifier = r.Form.Get("code_verifier")
	sum := sha256.Sum256([]byte(p.verifier))
	p.pkceOK = p.verifier != "" && base64.RawURLEncoding.EncodeToString(
		sum[:]) == code.challenge
	user, pass, basic := r.BasicAuth()
	p.secretOK = basic && user == fakeClientID && pass == fakeClientSecret ||
		r.Form.Get("client_secret") == fakeClientSecret
	w.Header().Set("Content-Type", "application/json")
	if !ok || !p.pkceOK || !p.secretOK {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "invalid_grant"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token": "ACCESS-TOKEN-VALUE", "token_type": "Bearer",
		"refresh_token": "REFRESH-TOKEN-VALUE",
		"id_token":      p.idToken(code.nonce)})
}

// idToken builds a valid token for nonce, then lets the knobs spoil it.
func (p *fakeIdP) idToken(nonce string) string {
	claims := map[string]any{
		"iss": p.srv.URL, "aud": fakeClientID, "sub": "u-1",
		"exp": ssoNow.Add(time.Hour).Unix(), "iat": ssoNow.Unix(),
		"nonce": nonce, "email": "Alice@Example.com",
		"email_verified": true, "name": "Alice Example",
		"groups": []string{"sre", "dev"},
	}
	if p.claims != nil {
		p.claims(claims)
	}
	key, kid := p.key, p.kid
	if p.signKey != nil {
		key = p.signKey
	}
	if p.signKid != "" {
		kid = p.signKid
	}
	opts := (&jose.SignerOptions{}).WithType("JWT").WithHeader(
		"kid", kid)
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
